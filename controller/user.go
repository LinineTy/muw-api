package controller

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/notification_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/QuantumNous/new-api/constant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type LoginRequest struct {
	Username          string `json:"username"`
	Password          string `json:"password"`
	PasswordEncrypted string `json:"password_encrypted"`
	EncryptionKeyID   string `json:"encryption_key_id"`
}

func GetPasswordEncryptionKey(c *gin.Context) {
	if !common.PasswordLoginEncryptionEnabled {
		common.ApiSuccess(c, gin.H{"enabled": false})
		return
	}
	keyID, publicKey := common.PasswordEncryptionPublicKey()
	if keyID == "" || publicKey == "" {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	common.ApiSuccess(c, gin.H{
		"enabled":    true,
		"kid":        keyID,
		"public_key": publicKey,
	})
}

func Login(c *gin.Context) {
	if !common.PasswordLoginEnabled {
		common.ApiErrorI18n(c, i18n.MsgUserPasswordLoginDisabled)
		return
	}
	var loginRequest LoginRequest
	err := common.DecodeJson(c.Request.Body, &loginRequest)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if !requirePreAuthChallenge(c) {
		return
	}
	username := loginRequest.Username
	password := loginRequest.Password
	if common.PasswordLoginEncryptionEnabled {
		if loginRequest.PasswordEncrypted == "" || loginRequest.EncryptionKeyID == "" {
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			return
		}
		password, err = common.DecryptPassword(loginRequest.PasswordEncrypted, loginRequest.EncryptionKeyID)
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgUserUsernameOrPasswordError)
			return
		}
	}
	if username == "" || password == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	user := model.User{
		Username: username,
		Password: password,
	}
	err = user.ValidateAndFill()
	if err != nil {
		switch {
		case errors.Is(err, model.ErrDatabase):
			common.SysLog(fmt.Sprintf("Login database error for user %s: %v", username, err))
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		case errors.Is(err, model.ErrUserEmptyCredentials):
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		case errors.Is(err, model.ErrUserBanned):
			common.ApiErrorLoginDenied(c, common.LoginStatusUserDisabled, i18n.MsgAuthUserBanned, user.Remark)
		default:
			common.ApiErrorI18n(c, i18n.MsgUserUsernameOrPasswordError)
		}
		return
	}

	setupLogin(&user, nil, c)
}

// loginMethodFromContext 根据请求路径推导登录方式，用于登录审计日志。
func loginMethodFromContext(c *gin.Context) string {
	if method := c.GetString("login_method"); method != "" {
		return method
	}
	switch c.FullPath() {
	case "/api/user/login":
		return "password"
	case "/api/user/login/2fa":
		return "2fa"
	case "/api/user/passkey/login/finish":
		return "passkey"
	case "/api/oauth/wechat":
		return "wechat"
	case "/api/oauth/telegram/login":
		return "telegram"
	case "/api/oauth/:provider":
		if provider := c.Param("provider"); provider != "" {
			return "oauth:" + provider
		}
		return "oauth"
	default:
		return "unknown"
	}
}

// recordLoginAudit 记录登录成功审计日志（对所有用户启用，仅记录成功，不记录失败）。
func recordLoginAudit(user *model.User, c *gin.Context) {
	method := loginMethodFromContext(c)
	ip := c.ClientIP()
	extra := model.AuditOther{
		LoginMethod: method,
		UserAgent:   c.Request.UserAgent(),
	}
	content := fmt.Sprintf("Logged in successfully via %s", method)
	params := map[string]any{
		"method": method,
	}
	if verifiedMethod := c.GetString("login_verification_method"); verifiedMethod != "" {
		params["verification_method"] = verifiedMethod
	}
	model.RecordLoginLog(user.Id, user.Role, user.Username, content, ip, "login", params, extra, c)
}

// setupLogin evaluates the shared login policy after primary authentication.
// Only a completed Passkey ceremony may go directly to session issuance. A
// pending legacy GitHub binding rewrite travels inside the challenge and is
// written only when the verification completes.
func setupLogin(user *model.User, migration *service.LegacyGitHubMigration, c *gin.Context) {
	challenge, err := service.StartLoginVerification(user, loginMethodFromContext(c), migration)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	if challenge != nil {
		setAuthNoStore(c)
		common.ApiSuccess(c, challenge)
		return
	}
	setupLoginAtAuthVersion(user, user.AuthVersion, c)
}

func setupLoginAtAuthVersion(user *model.User, expectedAuthVersion int64, c *gin.Context) {
	if user == nil || user.Id <= 0 || user.Status != common.UserStatusEnabled {
		reason := ""
		if user != nil && user.Id > 0 {
			if fullUser, err := model.GetUserById(user.Id, false); err == nil {
				reason = fullUser.Remark
			}
		}
		common.ApiErrorLoginDenied(c, common.LoginStatusUserDisabled, i18n.MsgAuthUserBanned, reason)
		return
	}
	currentUser, err := model.GetSelfUserById(user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var bundle *service.AuthBundle
	if expectedAuthVersion > 0 {
		bundle, err = service.CreateLoginSessionAtAuthVersion(
			user.Id,
			expectedAuthVersion,
			loginMethodFromContext(c),
			c.ClientIP(),
			c.Request.UserAgent(),
		)
	} else {
		bundle, err = service.CreateLoginSession(
			user.Id,
			loginMethodFromContext(c),
			c.ClientIP(),
			c.Request.UserAgent(),
		)
	}
	if err != nil {
		writeAuthSessionError(c, err)
		return
	}
	writeLoginResponse(c, currentUser, bundle)
}

func writeLoginResponse(c *gin.Context, user *model.User, bundle *service.AuthBundle) {
	c.Set("login_method", bundle.Session.LoginMethod)
	model.UpdateUserLastLoginAt(user.Id)
	service.WriteRefreshCookie(c, bundle.RefreshToken)
	setAuthNoStore(c)
	recordLoginAudit(user, c)
	// 若本次登录为新会话腾位淘汰了最老活跃会话，追加一条 login.session_evicted 日志说明。
	if bundle.EvictedSessions > 0 {
		model.RecordLoginLog(
			user.Id, user.Role, user.Username,
			fmt.Sprintf("Evicted %d stale session(s) to make room for a new login", bundle.EvictedSessions),
			c.ClientIP(),
			"login.session_evicted",
			map[string]any{"count": bundle.EvictedSessions},
			model.AuditOther{LoginMethod: loginMethodFromContext(c), UserAgent: c.Request.UserAgent()},
			c,
		)
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "",
		"success": true,
		"data": gin.H{
			"access_token":      bundle.AccessToken,
			"token_type":        bundle.TokenType,
			"access_expires_at": bundle.AccessExpiresAt,
			"session":           bundle.Session,
			"user":              buildSelfUserData(user),
		},
	})
}

func Register(c *gin.Context) {
	if !common.RegisterEnabled {
		common.ApiErrorI18n(c, i18n.MsgUserRegisterDisabled)
		return
	}
	if !common.PasswordRegisterEnabled {
		common.ApiErrorI18n(c, i18n.MsgUserPasswordRegisterDisabled)
		return
	}
	if !requirePreAuthChallenge(c) {
		return
	}
	var user model.User
	err := common.DecodeJson(c.Request.Body, &user)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	user.Username = strings.TrimSpace(user.Username)
	user.Email = model.NormalizeEmail(user.Email)
	if user.Username == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err := common.Validate.Struct(&user); err != nil {
		common.ApiErrorI18n(c, i18n.MsgUserInputInvalid, map[string]any{"Error": err.Error()})
		return
	}
	if common.EmailVerificationEnabled {
		if user.Email == "" || user.VerificationCode == "" {
			common.ApiErrorI18n(c, i18n.MsgUserEmailVerificationRequired)
			return
		}
		if !common.VerifyCodeWithKey(user.Email, user.VerificationCode, common.EmailVerificationPurpose) {
			common.ApiErrorI18n(c, i18n.MsgUserVerificationCodeError)
			return
		}
		if err := model.EnsureEmailAvailable(user.Email, 0); err != nil {
			if errors.Is(err, model.ErrEmailAlreadyTaken) {
				common.ApiErrorI18n(c, i18n.MsgUserEmailAlreadyTaken)
				return
			}
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
			return
		}
	}
	emailForExistCheck := ""
	if common.EmailVerificationEnabled {
		emailForExistCheck = user.Email
	}
	exist, err := model.CheckUserExistOrDeleted(user.Username, emailForExistCheck)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		common.SysLog(fmt.Sprintf("CheckUserExistOrDeleted error: %v", err))
		return
	}
	if exist {
		common.ApiErrorI18n(c, i18n.MsgUserExists)
		return
	}
	affCode := user.AffCode // this code is the inviter's code, not the user's own code
	inviterId := 0
	if affCode != "" && operation_setting.AffiliateProgramEnabled {
		inviterId, _ = model.GetUserIdByAffCode(affCode)
	}

	cleanUser := model.User{
		Username:    user.Username,
		Password:    user.Password,
		DisplayName: user.Username,
		InviterId:   inviterId,
		Role:        common.RoleCommonUser, // 明确设置角色为普通用户
		Group:       common.DefaultUserGroup,
	}
	if common.EmailVerificationEnabled {
		cleanUser.Email = user.Email
	}
	if err := cleanUser.Insert(inviterId); err != nil {
		if errors.Is(err, model.ErrEmailAlreadyTaken) {
			common.ApiErrorI18n(c, i18n.MsgUserEmailAlreadyTaken)
			return
		}
		if errors.Is(err, model.ErrUserLimitReached) {
			common.ApiErrorI18n(c, i18n.MsgUserLimitReached)
			return
		}
		common.ApiError(c, err)
		return
	}

	// 激活制开启时，新注册账号为"待激活"临时账号：gorm default:1 会吞零值，
	// 需在 Insert 后显式置 0，登录后由激活页填邀请码转正。
	if common.InviteCodeRegisterEnabled {
		if err := model.DB.Model(&model.User{}).Where("id = ?", cleanUser.Id).Update("activated", 0).Error; err != nil {
			common.SysError("failed to mark new user as pending activation: " + err.Error())
		}
	}

	// 获取插入后的用户ID
	var insertedUser model.User
	if err := model.DB.Where("username = ?", cleanUser.Username).First(&insertedUser).Error; err != nil {
		common.ApiErrorI18n(c, i18n.MsgUserRegisterFailed)
		return
	}
	// 生成默认令牌
	if constant.GenerateDefaultToken {
		key, err := common.GenerateKey()
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgUserDefaultTokenFailed)
			common.SysLog("failed to generate token key: " + err.Error())
			return
		}
		// 生成默认令牌
		token := model.Token{
			UserId:             insertedUser.Id, // 使用插入后的用户ID
			Name:               cleanUser.Username + "的初始令牌",
			Key:                key,
			CreatedTime:        common.GetTimestamp(),
			AccessedTime:       common.GetTimestamp(),
			ExpiredTime:        -1,     // 永不过期
			RemainQuota:        500000, // 示例额度
			UnlimitedQuota:     true,
			ModelLimitsEnabled: false,
		}
		token.AllowUserQuotaQuery = true
		if setting.DefaultUseAutoGroup {
			token.Group = "auto"
		}
		if err := token.Insert(); err != nil {
			common.ApiErrorI18n(c, i18n.MsgCreateDefaultTokenErr)
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

type activateInviteRequest struct {
	InviteCode string `json:"invite_code"`
	// ChallengeId/Nonce 是激活页人机校验（PoW）凭据，见 controller/activation_pow.go。
	ChallengeId string `json:"challenge_id"`
	Nonce       string `json:"nonce"`
	// Website 是隐形蜜罐字段：真人看不到也填不到（off-screen + tabindex=-1 + aria-hidden），
	// 只有遍历表单的自动化脚本会填。非空即判自动化提交，直接处置且不消费邀请码名额。
	Website string `json:"website"`
}

// ActivateInviteCode 激活制下，待激活账号在专属激活页提交邀请码转正。
// 复用邀请码占位（OccupyInviteCode）保证并发下名额不超发；成功置 activated=1 并
// 登记使用记录，任一步失败回滚占位。已激活用户调用直接拒绝。
func ActivateInviteCode(c *gin.Context) {
	if !common.InviteCodeRegisterEnabled {
		common.ApiErrorI18n(c, i18n.MsgUserNotActivated)
		return
	}
	id := c.GetInt("id")
	if id == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	var current model.User
	if err := model.DB.Select("activated").First(&current, "id = ?", id).Error; err != nil {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	if current.Activated == 1 {
		common.ApiErrorI18n(c, i18n.MsgUserAlreadyActivated)
		return
	}
	var req activateInviteRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	inviteCode := strings.TrimSpace(req.InviteCode)
	if inviteCode == "" {
		common.ApiErrorI18n(c, i18n.MsgInviteCodeRequired)
		return
	}
	// 1) 隐形蜜罐（option ActivationHoneypotEnabled）：命中即自动化（真人碰不到这个字段）。
	// 对外仍回"无效邀请码"，不向脚本暴露自己踩了哪一道。
	if common.ActivationHoneypotEnabled && strings.TrimSpace(req.Website) != "" {
		if err := model.DisableUserByTrap(id, common.HoneypotBanReason); err != nil {
			common.SysError("disable honeypot user failed: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
			return
		}
		common.SysLog(fmt.Sprintf("蜜罐命中: user_id=%d, ip=%s", id, c.ClientIP()))
		model.RecordLog(id, model.LogTypeSystem, common.NewMessage("Honeypot triggered, account disabled"))
		model.RecordOperationAuditLog(id, c.GetInt("role"), "蜜罐命中，账号已停用", c.ClientIP(),
			"invite.honeypot_hit", map[string]any{
				"field":  "website",
				"length": len(strings.TrimSpace(req.Website)),
			}, nil, nil, c)
		common.ApiErrorI18n(c, i18n.MsgInviteCodeInvalid)
		return
	}

	// 2) 人机校验（PoW）：难度非 0 时每次激活都要带一道通过校验的挑战。
	powPassed := false
	if common.ActivationPoWBitsEffective() > 0 {
		switch err := model.ConsumePoWChallenge(req.ChallengeId, model.PoWPurposeActivation, id, req.Nonce); {
		case err == nil:
			powPassed = true
		case errors.Is(err, model.ErrPoWNotFound), errors.Is(err, model.ErrPoWExpired):
			securityCheckError(c, CodeActivationVerificationRequired)
			return
		case errors.Is(err, model.ErrPoWInvalidNonce):
			securityCheckError(c, CodeActivationVerificationFailed)
			return
		case errors.Is(err, model.ErrPoWUserMismatch):
			common.SysLog(fmt.Sprintf("activation pow challenge user mismatch: user_id=%d", id))
			securityCheckError(c, CodeActivationVerificationFailed)
			return
		default:
			common.SysError("consume activation pow challenge failed: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
			return
		}
	}

	codeId, isTrap, err := model.OccupyInviteCode(inviteCode)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInviteCodeInvalid):
			common.ApiErrorI18n(c, i18n.MsgInviteCodeInvalid)
		case errors.Is(err, model.ErrInviteCodeDisabled):
			common.ApiErrorI18n(c, i18n.MsgInviteCodeDisabled)
		case errors.Is(err, model.ErrInviteCodeUsed):
			common.ApiErrorI18n(c, i18n.MsgInviteCodeUsed)
		case errors.Is(err, model.ErrInviteCodeExpired):
			common.ApiErrorI18n(c, i18n.MsgInviteCodeExpired)
		default:
			common.SysError("occupy invite code error: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		}
		return
	}
	if isTrap {
		// 钓鱼邀请码：占用、名额与审计流程同普通邀请码（占位与 MarkInviteCodeUsed 照走）。
		// 处置不是立即停用，而是落一条宽限记录：用户在宽限期内用**有效邀请码**完成激活
		// 即结清记录、免于停用；到期仍未激活的由定时任务统一停用（见
		// system_task_handlers.go 的 inviteTrapGraceHandler）。对外仍按"无效邀请码"回复，
		// 不暴露钩子；本人下次进激活页会看到剩余时间提示。
		grace, err := model.StartInviteTrapGrace(id, codeId, c.ClientIP(), c.Request.UserAgent())
		if err != nil {
			_ = model.ReleaseInviteCode(codeId)
			common.SysError("start invite trap grace failed: " + err.Error())
			common.ApiErrorI18n(c, i18n.MsgDatabaseError)
			return
		}
		if err := model.MarkInviteCodeUsed(codeId, id); err != nil {
			common.SysError("mark invite code used failed: " + err.Error())
		}
		if powPassed {
			// 通过校验只作记录，不放行：人机校验只提高成本、不证明是真人（脚本同样算得出），
			// 因此宽限照走 —— 窗口内仍须用有效邀请码激活，否则到期照旧停用。
			model.RecordOperationAuditLog(id, c.GetInt("role"), "钓鱼码命中并通过人机校验",
				c.ClientIP(), "invite.trap_verified", map[string]any{
					"code_id":   codeId,
					"hit_count": grace.HitCount,
					"pow_bits":  common.ActivationPoWBitsEffective(),
				}, nil, nil, c)
		}
		common.SysLog(fmt.Sprintf("钓鱼码命中: user_id=%d, code_id=%d, ip=%s, hit_count=%d, expire_at=%d, pow_passed=%v",
			id, codeId, c.ClientIP(), grace.HitCount, grace.ExpireAt, powPassed))
		model.RecordLog(id, model.LogTypeSystem, common.NewMessage("Trap invite code hit"))
		// 审计独立落一条（category=security）：RecordAuditLog 自动补 IP/UA/路由/请求号，
		// 便于在「使用日志 → 审计」按事件取证；action 机器可读，content 为展示文案。
		model.RecordOperationAuditLog(id, c.GetInt("role"), "钓鱼码命中", c.ClientIP(),
			"invite.trap_hit", map[string]any{
				"code_id":   codeId,
				"hit_count": grace.HitCount,
				"expire_at": grace.ExpireAt,
			}, nil, nil, c)
		common.ApiErrorI18n(c, i18n.MsgInviteCodeInvalid)
		return
	}
	if err := model.ActivateUserById(id); err != nil {
		_ = model.ReleaseInviteCode(codeId)
		common.SysError("activate user failed: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	notifyInviteActivated(id, "激活成功")
	// 激活成功即结清宽限记录（没有未结记录时是空操作）。
	if err := model.ResolveInviteTrapGrace(id, model.InviteTrapGraceReasonActivated); err != nil {
		common.SysError("resolve invite trap grace failed: " + err.Error())
	}
	// 登记该用户对邀请码的使用；失败不影响激活（仅影响管理端使用统计）。
	if err := model.MarkInviteCodeUsed(codeId, id); err != nil {
		common.SysError("mark invite code used failed: " + err.Error())
	}
	// 激活也留一条通用日志（系统类型）：此前邀请码链路一条日志都不写，运营无从按
	// 「系统」类型回溯激活记录；与兑换码充值、订阅等路径保持一致。
	model.RecordLog(id, model.LogTypeSystem, common.NewMessage("Invite code activated"))
	updatedUser, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildSelfUserData(updatedUser),
	})
}

// GetInviteTrapGraceStatus 激活页用：返回本人是否有未结的钩子宽限、截止时间与剩余秒数。
// 有宽限意味着本人提交过钓鱼邀请码——宽限期内用有效邀请码激活即可免于停用，前端据此
// 显示倒计时提醒。到期仍未激活的处置由定时任务完成（本接口只读）。
func GetInviteTrapGraceStatus(c *gin.Context) {
	id := c.GetInt("id")
	if id == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	record, err := model.GetUnresolvedInviteTrapGrace(id)
	if err != nil {
		common.SysError("get invite trap grace failed: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	now := common.GetTimestamp()
	if record == nil || record.ExpireAt <= now {
		common.ApiSuccess(c, gin.H{"pending": false})
		return
	}
	common.ApiSuccess(c, gin.H{
		"pending":           true,
		"expire_at":         record.ExpireAt,
		"remaining_seconds": record.ExpireAt - now,
	})
}

func GetAllUsers(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	sortOptions := model.NewUserSortOptions(c.Query("sort_by"), c.Query("sort_order"))
	users, total, err := model.GetAllUsers(pageInfo, sortOptions)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(attachPlaygroundSpaceUsage(users))

	common.ApiSuccess(c, pageInfo)
	return
}

// userWithSpaceUsage 用户列表项附带云空间用量（不污染 User 模型）。
type userWithSpaceUsage struct {
	model.User
	SpaceUsedBytes int64 `json:"space_used_bytes"`
}

// attachPlaygroundSpaceUsage 为一批用户批量统计云空间已用字节并附加到响应项。
func attachPlaygroundSpaceUsage(users []*model.User) []userWithSpaceUsage {
	items := make([]userWithSpaceUsage, 0, len(users))
	if len(users) == 0 {
		return items
	}
	ids := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
	}
	usage, err := model.SumPlaygroundImageSizesByUserIds(ids)
	if err != nil {
		common.SysError(fmt.Sprintf("failed to sum playground image usage for %d users: %s", len(ids), err.Error()))
		usage = nil
	}
	for _, user := range users {
		item := userWithSpaceUsage{User: *user}
		if usage != nil {
			item.SpaceUsedBytes = usage[user.Id]
		}
		items = append(items, item)
	}
	return items
}

func SearchUsers(c *gin.Context) {
	keyword := c.Query("keyword")
	group := c.Query("group")
	var role *int
	if roleStr := c.Query("role"); roleStr != "" {
		if parsed, err := strconv.Atoi(roleStr); err == nil {
			role = &parsed
		}
	}
	var status *int
	if statusStr := c.Query("status"); statusStr != "" {
		if parsed, err := strconv.Atoi(statusStr); err == nil {
			status = &parsed
		}
	}
	var activated *int
	if activatedStr := c.Query("activated"); activatedStr != "" {
		if parsed, err := strconv.Atoi(activatedStr); err == nil {
			activated = &parsed
		}
	}
	pageInfo := common.GetPageQuery(c)
	sortOptions := model.NewUserSortOptions(c.Query("sort_by"), c.Query("sort_order"))
	users, total, err := model.SearchUsers(keyword, group, role, status, activated, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), sortOptions)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(attachPlaygroundSpaceUsage(users))
	common.ApiSuccess(c, pageInfo)
	return
}

func canManageTargetRole(myRole int, targetRole int) bool {
	return myRole == common.RoleRootUser || myRole > targetRole
}

func GetUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, user.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}
	user.AdminPermissions = authz.Capabilities(user.Id, user.Role)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    user,
	})
	return
}

type TransferAffQuotaRequest struct {
	Quota int `json:"quota" binding:"required"`
}

func TransferAffQuota(c *gin.Context) {
	id := c.GetInt("id")
	user, err := model.GetUserById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tran := TransferAffQuotaRequest{}
	if err := c.ShouldBindJSON(&tran); err != nil {
		common.ApiError(c, err)
		return
	}
	err = user.TransferAffQuotaToQuota(tran.Quota)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgUserTransferFailed, map[string]any{"Error": err.Error()})
		return
	}
	common.ApiSuccessI18n(c, i18n.MsgUserTransferSuccess, nil)
}

func GetAffCode(c *gin.Context) {
	id := c.GetInt("id")
	user, err := model.GetUserById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if user.AffCode == "" {
		user.AffCode = common.GetRandomString(4)
		if err := user.Update(false); err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    user.AffCode,
	})
	return
}

func GetSelf(c *gin.Context) {
	id := c.GetInt("id")
	userRole := c.GetInt("role")
	user, err := model.GetSelfUserById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	responseData := buildSelfUserData(user)
	// The authenticated role is loaded from GetUserCache. It should equal the
	// row role, but use it for capabilities so GetSelf and login/refresh remain
	// consistent with the authorization decision made for this request.
	permissions := calculateUserPermissions(userRole)
	permissions["admin_permissions"] = authz.Capabilities(id, userRole)
	responseData["permissions"] = permissions

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    responseData,
	})
	return
}

// buildSelfUserData is the single safe dashboard-user DTO used by GetSelf,
// login and refresh. It intentionally excludes password, management PAT and
// administrator-only remarks.
func buildSelfUserData(user *model.User) map[string]any {
	userSetting := user.GetSetting()
	permissions := calculateUserPermissions(user.Role)
	permissions["admin_permissions"] = authz.Capabilities(user.Id, user.Role)
	return map[string]any{
		"id":                   user.Id,
		"username":             user.Username,
		"display_name":         user.DisplayName,
		"has_password":         user.HasPassword,
		"role":                 user.Role,
		"status":               user.Status,
		"activated":            user.Activated == 1,
		"email":                user.Email,
		"github_id":            user.GitHubId,
		"discord_id":           user.DiscordId,
		"oidc_id":              user.OidcId,
		"wechat_id":            user.WeChatId,
		"telegram_id":          user.TelegramId,
		"group":                user.Group,
		"quota":                user.Quota,
		"used_quota":           user.UsedQuota,
		"request_count":        user.RequestCount,
		"aff_code":             user.AffCode,
		"api_label":            user.ApiLabel,
		"api_domains":          common.ApiDomains,
		"api_domain":           common.PrimaryApiDomain(),
		"aff_count":            user.AffCount,
		"aff_quota":            user.AffQuota,
		"aff_history_quota":    user.AffHistoryQuota,
		"inviter_id":           user.InviterId,
		"linux_do_id":          user.LinuxDOId,
		"linux_do_trust_level": user.LinuxDOTrustLevel,
		"group_auto":           user.GroupAuto,
		"notify_email":         user.NotifyEmail,
		"avatar":               user.Avatar,
		"setting":              user.Setting,
		"preference_policy":    common.GetUserPreferencePolicy(),
		"sidebar_modules":      userSetting.SidebarModules, // 正确提取sidebar_modules字段
		"log_list_prefs":       userSetting.LogListPrefs,
		"permissions":          permissions,
	}
}

// 计算用户权限的辅助函数
func calculateUserPermissions(userRole int) map[string]any {
	permissions := map[string]any{}

	// 根据用户角色计算权限
	if userRole == common.RoleRootUser {
		// 超级管理员不需要边栏设置功能
		permissions["sidebar_settings"] = false
		permissions["sidebar_modules"] = map[string]any{}
	} else if userRole == common.RoleAdminUser {
		// 管理员可以设置边栏，但不包含系统设置功能
		permissions["sidebar_settings"] = true
		permissions["sidebar_modules"] = map[string]any{
			"admin": map[string]any{
				"setting": false, // 管理员不能访问系统设置
			},
		}
	} else {
		// 普通用户只能设置个人功能，不包含管理员区域
		permissions["sidebar_settings"] = true
		permissions["sidebar_modules"] = map[string]any{
			"admin": false, // 普通用户不能访问管理员区域
		}
	}

	return permissions
}

// 根据用户角色生成默认的边栏配置
func generateDefaultSidebarConfig(userRole int) string {
	defaultConfig := map[string]any{}

	// 聊天区域 - 所有用户都可以访问
	defaultConfig["chat"] = map[string]any{
		"enabled":    true,
		"playground": true,
		"chat":       true,
	}

	// 控制台区域 - 所有用户都可以访问
	defaultConfig["console"] = map[string]any{
		"enabled":    true,
		"detail":     true,
		"token":      true,
		"log":        true,
		"midjourney": true,
		"task":       true,
	}

	// 个人中心区域 - 所有用户都可以访问
	defaultConfig["personal"] = map[string]any{
		"enabled":  true,
		"topup":    true,
		"personal": true,
	}

	// 管理员区域 - 根据角色决定
	if userRole == common.RoleAdminUser {
		// 管理员可以访问管理员区域，但不能访问系统设置
		defaultConfig["admin"] = map[string]any{
			"enabled":    true,
			"channel":    true,
			"models":     true,
			"redemption": true,
			"user":       true,
			"setting":    false, // 管理员不能访问系统设置
		}
	} else if userRole == common.RoleRootUser {
		// 超级管理员可以访问所有功能
		defaultConfig["admin"] = map[string]any{
			"enabled":    true,
			"channel":    true,
			"models":     true,
			"redemption": true,
			"user":       true,
			"setting":    true,
		}
	}
	// 普通用户不包含admin区域

	// 转换为JSON字符串
	configBytes, err := common.Marshal(defaultConfig)
	if err != nil {
		common.SysLog("生成默认边栏配置失败: " + err.Error())
		return ""
	}

	return string(configBytes)
}

func GetUserModels(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		id = c.GetInt("id")
	}
	user, err := model.GetUserCache(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups := service.GetUserUsableGroups(user.Group)
	group := c.Query("group")
	var groupsToQuery []string
	switch {
	case group == "":
		for g := range groups {
			groupsToQuery = append(groupsToQuery, g)
		}
	case group == "auto":
		if _, ok := groups[group]; ok {
			groupsToQuery = service.GetUserAutoGroup(user.Group)
		}
	default:
		if _, ok := groups[group]; ok {
			groupsToQuery = []string{group}
		}
	}
	enabledModels := service.GetGroupsEnabledModels(groupsToQuery)
	// capability=<endpoint> 只保留声明该端点的模型（游乐场绘图 tab 用它取图片模型列表）；
	// 缺省时不做过滤，老调用方拿到的列表与以前一致。
	if capability := strings.TrimSpace(c.Query("capability")); capability != "" {
		enabledModels = service.FilterModelsByEndpoint(enabledModels, constant.EndpointType(capability))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    enabledModels,
	})
}

func UpdateUser(c *gin.Context) {
	var updatedUser model.User
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err := common.Unmarshal(bodyBytes, &updatedUser); err != nil || updatedUser.Id == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	// 云空间容量/禁图仅当请求体显式携带该字段才更新（缺失保持原值）。否则旧前端
	// 缓存或第三方脚本更新用户时缺字段，会把已购容量静默清零、或悄悄解除管理员封禁。
	var presentFields map[string]interface{}
	spaceCapacityPresent := false
	playgroundImageDisabledPresent := false
	creditScoreExemptPresent := false
	apiLabelPresent := false
	if err := common.Unmarshal(bodyBytes, &presentFields); err == nil {
		_, spaceCapacityPresent = presentFields["space_capacity"]
		_, playgroundImageDisabledPresent = presentFields["playground_image_disabled"]
		_, creditScoreExemptPresent = presentFields["credit_score_exempt"]
		_, apiLabelPresent = presentFields["api_label"]
	}
	updatedUser.Username = strings.TrimSpace(updatedUser.Username)
	if updatedUser.Username == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err := common.Validate.StructExcept(&updatedUser, "Password"); err != nil {
		common.ApiErrorI18n(c, i18n.MsgUserInputInvalid, map[string]any{"Error": err.Error()})
		return
	}
	originUser, err := model.GetUserById(updatedUser.Id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !spaceCapacityPresent {
		updatedUser.SpaceCapacity = originUser.SpaceCapacity
	}
	if !playgroundImageDisabledPresent {
		updatedUser.PlaygroundImageDisabled = originUser.PlaygroundImageDisabled
	}
	if !creditScoreExemptPresent {
		updatedUser.CreditScoreExempt = originUser.CreditScoreExempt
	}
	// 专属域前缀只认显式提交：缺失时保持原值，避免旧前端保存用户时把已分配前缀清空。
	// 请求里的前缀必须在覆盖回原值之前取走，否则这里永远是「没有变化」。
	requestedApiLabel := strings.ToLower(strings.TrimSpace(updatedUser.ApiLabel))
	updatedUser.ApiLabel = originUser.ApiLabel
	apiLabelToApply := ""
	apiLabelChanged := false
	if apiLabelPresent {
		label := requestedApiLabel
		if label != originUser.ApiLabel && label != "" {
			if !validApiLabelPrefix(label) {
				common.ApiErrorI18n(c, i18n.MsgUserInputInvalid, map[string]any{"Error": "API 前缀只能包含小写字母、数字和连字符，长度 3-32，且不能以连字符开头或结尾"})
				return
			}
			taken, lookupErr := model.IsApiLabelTaken(label, updatedUser.Id)
			if lookupErr != nil {
				common.ApiError(c, lookupErr)
				return
			}
			if taken {
				common.ApiErrorI18n(c, i18n.MsgUserInputInvalid, map[string]any{"Error": "该 API 前缀已被其他账号占用"})
				return
			}
		}
		if label != originUser.ApiLabel {
			apiLabelToApply = label
			apiLabelChanged = true
		}
		updatedUser.ApiLabel = label
	}
	if updatedUser.Role != common.RoleGuestUser && updatedUser.Role != originUser.Role {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	updatedUser.Role = originUser.Role
	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, originUser.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		return
	}
	updatePassword := updatedUser.Password != ""
	auditParams := map[string]any{
		"username": originUser.Username,
		"id":       updatedUser.Id,
	}
	// Resetting a password or rewriting the admin permission matrix changes what
	// the managed account can do or who can sign in to it.
	if updatePassword || updatedUser.AdminPermissions != nil {
		authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserUpdate, service.AdminUserContext{UserID: updatedUser.Id})
		if authorization == nil {
			return
		}
		auditParams["verification_method"] = authorization.Method
		auditParams["password_reset"] = updatePassword
		auditParams["admin_permissions_updated"] = updatedUser.AdminPermissions != nil
	}
	authzTouched := false
	groupChanged := false
	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := updatedUser.EditWithTx(tx, updatePassword); err != nil {
			return err
		}
		// 专属域前缀单独条件更新：EditWithTx 的字段白名单不含 api_label，
		// 也不能加进去——UpdateSelf 等通用路径会用零值把它清空。
		if apiLabelChanged {
			if err := model.UpdateUserApiLabelTx(tx, updatedUser.Id, apiLabelToApply, originUser.ApiLabel); err != nil {
				return err
			}
		}
		// 管理员改组即建固定分组钉（介入即固定）：组发生变化且目标组合法时，
		// 在同一事务内以 admin 来源建钉（单钉替换）。钉组与当前组一致 → 只记钉不动组。
		// 订阅分组功能未关闭、目标组存在于分组倍率配置才建钉，否则保持原有编辑行为。
		if common.SubscriptionGroupUpgradeEnabled &&
			updatedUser.Group != "" && updatedUser.Group != originUser.Group {
			if _, ok := ratio_setting.GetGroupRatioCopy()[updatedUser.Group]; ok {
				if _, err := model.PinUserGroupTx(tx, updatedUser.Id, updatedUser.Group,
					model.GroupPinSourceAdmin, "admin user update", c.GetInt("id")); err != nil {
					return err
				}
				groupChanged = true
			}
		}
		touched, err := updateAdminPermissionsForUserInTx(c, tx, updatedUser.Id, originUser.Role, updatedUser.AdminPermissions)
		authzTouched = touched
		return err
	}); err != nil {
		common.ApiError(c, err)
		return
	}
	if groupChanged {
		notifyGroupChanged(updatedUser.Id, originUser.Group, updatedUser.Group)
		if err := model.RefreshUserGroupCache(updatedUser.Id); err != nil {
			common.SysError(fmt.Sprintf("failed to refresh user group cache after admin group change for user %d: %v", updatedUser.Id, err))
		}
	}
	if authzTouched {
		if err := authz.ReloadPolicy(); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if updatedUser.AuthVersion > originUser.AuthVersion {
		if _, err := model.RevokeAllUserSessions(updatedUser.Id, "admin_user_update"); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if err := model.PublishUserAuthCache(updatedUser.Id); err != nil {
		common.ApiError(c, err)
		return
	}
	if apiLabelChanged {
		notifyApiDomainChanged(c, updatedUser.Id, originUser.ApiLabel, apiLabelToApply)
	}
	if updatePassword {
		notifyPasswordChanged(c, updatedUser.Id, "管理员重置")
	}
	recordManageAuditFor(c, updatedUser.Id, "user.update", auditParams)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func AdminClearUserBinding(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	bindingType := strings.ToLower(strings.TrimSpace(c.Param("binding_type")))
	if bindingType == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, user.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}
	authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserBindingClear, service.AdminUserBindingContext{UserID: user.Id, BindingType: bindingType})
	if authorization == nil {
		return
	}

	if err := user.ClearBinding(bindingType); err != nil {
		common.ApiError(c, err)
		return
	}

	recordManageAuditFor(c, user.Id, "user.binding_clear", map[string]any{
		"bindingType":         bindingType,
		"username":            user.Username,
		"verification_method": authorization.Method,
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "success",
	})
}

func UpdateSelf(c *gin.Context) {
	var requestData map[string]any
	if err := common.DecodeJson(c.Request.Body, &requestData); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	passwordRequested := false
	if value, exists := requestData["password"]; exists && value != nil {
		password, isString := value.(string)
		passwordRequested = !isString || password != ""
	}
	succeeded, notificationFailed := false, false
	if passwordRequested {
		defer func() {
			recordUserSecurityAudit(c, c.GetInt("id"), "user.password_change", map[string]any{"success": succeeded, "notification_failed": notificationFailed})
		}()
	}
	// 检查是否是用户设置更新请求 (sidebar_modules 或 language)
	if sidebarModules, sidebarExists := requestData["sidebar_modules"]; sidebarExists && !passwordRequested {
		userId := c.GetInt("id")
		user, err := model.GetUserById(userId, false)
		if err != nil {
			common.ApiError(c, err)
			return
		}

		// 获取当前用户设置
		currentSetting := user.GetSetting()

		// 更新sidebar_modules字段
		if sidebarModulesStr, ok := sidebarModules.(string); ok {
			currentSetting.SidebarModules = sidebarModulesStr
		}

		if err := model.UpdateUserSetting(user.Id, currentSetting); err != nil {
			common.ApiErrorI18n(c, i18n.MsgUpdateFailed)
			return
		}

		common.ApiSuccessI18n(c, i18n.MsgUpdateSuccess, nil)
		return
	}

	// 使用日志页显示偏好（JSON 字符串，整段替换）：只有这个页面会写，不与通知设置相互覆盖。
	if logListPrefs, prefsExist := requestData["log_list_prefs"]; prefsExist && !passwordRequested {
		prefsStr, ok := logListPrefs.(string)
		if !ok || len(prefsStr) > 2000 {
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			return
		}
		user, err := model.GetUserById(c.GetInt("id"), false)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		currentSetting := user.GetSetting()
		currentSetting.LogListPrefs = prefsStr
		if err := model.UpdateUserSetting(user.Id, currentSetting); err != nil {
			common.ApiErrorI18n(c, i18n.MsgUpdateFailed)
			return
		}
		common.ApiSuccessI18n(c, i18n.MsgUpdateSuccess, nil)
		return
	}

	// 检查是否是语言偏好更新请求
	if language, langExists := requestData["language"]; langExists && !passwordRequested {
		userId := c.GetInt("id")
		user, err := model.GetUserById(userId, false)
		if err != nil {
			common.ApiError(c, err)
			return
		}

		// 获取当前用户设置
		currentSetting := user.GetSetting()

		// 更新language字段
		if langStr, ok := language.(string); ok {
			currentSetting.Language = langStr
		}

		if err := model.UpdateUserSetting(user.Id, currentSetting); err != nil {
			common.ApiErrorI18n(c, i18n.MsgUpdateFailed)
			return
		}

		common.ApiSuccessI18n(c, i18n.MsgUpdateSuccess, nil)
		return
	}

	// 原有的用户信息更新逻辑
	var user model.User
	requestDataBytes, err := common.Marshal(requestData)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err = common.Unmarshal(requestDataBytes, &user); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	if err := common.Validate.StructExcept(&user, "Password"); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidInput)
		return
	}

	cleanUser := model.User{
		Id:          c.GetInt("id"),
		Username:    user.Username,
		Password:    user.Password,
		DisplayName: user.DisplayName,
	}
	if user.Password != "" {
		identity, ok := middleware.GetStepUpIdentity(c)
		if !ok {
			writeSecurityOperationError(c, service.ErrAuthTokenInvalid)
			return
		}
		current, err := model.GetUserById(identity.UserID, true)
		if err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		firstPassword := current.Password == ""
		scope := service.VerificationScopePasswordChange
		if firstPassword {
			scope = service.VerificationScopePasswordSet
		}
		if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: scope}) == nil {
			return
		}
		cleanUser.OriginalPassword = user.OriginalPassword
		if err := model.ChangeUserPassword(identity, &cleanUser, firstPassword); err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		succeeded = true
		notificationFailed = !notifyPasswordChanged(c, current.Id, "本人修改")
		if err := model.PublishUserAuthCache(cleanUser.Id); err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		bundle, err := service.AdvanceCurrentSessionToUserVersion(identity, "password_changed")
		if err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		data := authRotationData(bundle)
		data["has_password"] = true
		data["notification_warning"] = notificationFailed
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
			"data":    data,
		})
		return
	}
	if err := cleanUser.Update(false); err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
	return
}

func DeleteUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	originUser, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	myRole := c.GetInt("role")
	if myRole <= originUser.Role {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		return
	}
	authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserDelete, service.AdminUserContext{UserID: originUser.Id})
	if authorization == nil {
		return
	}
	revokedAccessTokens, err := model.HardDeleteUserById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, originUser.Id, "user.delete", map[string]any{
		"username":              originUser.Username,
		"id":                    originUser.Id,
		"verification_method":   authorization.Method,
		"revoked_access_tokens": revokedAccessTokens,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func DeleteSelf(c *gin.Context) {
	setAuthNoStore(c)
	succeeded := false
	var revokedAccessTokens int64
	defer func() {
		params := map[string]any{"success": succeeded}
		if succeeded {
			params["revoked_access_tokens"] = revokedAccessTokens
		}
		recordUserSecurityAudit(c, c.GetInt("id"), "user.account_delete", params)
	}()
	if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeAccountDelete}) == nil {
		return
	}
	identity, _ := middleware.GetStepUpIdentity(c)
	var err error
	if revokedAccessTokens, err = model.DeleteUserForSession(identity); err != nil {
		if errors.Is(err, model.ErrCannotDeleteRootUser) {
			common.ApiErrorI18n(c, i18n.MsgUserCannotDeleteRootUser)
			return
		}
		writeSecurityOperationError(c, err)
		return
	}
	succeeded = true
	service.ClearRefreshCookie(c)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    gin.H{},
	})
}

func CreateUser(c *gin.Context) {
	var user model.User
	err := common.DecodeJson(c.Request.Body, &user)
	user.Username = strings.TrimSpace(user.Username)
	if err != nil || user.Username == "" || user.Password == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if err := common.Validate.Struct(&user); err != nil {
		common.ApiErrorI18n(c, i18n.MsgUserInputInvalid, map[string]any{"Error": err.Error()})
		return
	}
	if !common.IsValidateRole(user.Role) {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if user.DisplayName == "" {
		user.DisplayName = user.Username
	}
	myRole := c.GetInt("role")
	if user.Role >= myRole {
		common.ApiErrorI18n(c, i18n.MsgUserCannotCreateHigherLevel)
		return
	}
	auditParams := map[string]any{"role": user.Role}
	// Creating an administrator grants privilege just like promoting one.
	if user.Role >= common.RoleAdminUser {
		authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserCreate, service.AdminUserCreateContext{Role: user.Role})
		if authorization == nil {
			return
		}
		auditParams["verification_method"] = authorization.Method
	}
	// Even for admin users, we cannot fully trust them!
	cleanUser := model.User{
		Username:    user.Username,
		Password:    user.Password,
		DisplayName: user.DisplayName,
		Role:        user.Role, // 保持管理员设置的角色
		Group:       common.DefaultUserGroup,
	}
	authzTouched := false
	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := cleanUser.InsertWithTx(tx, 0); err != nil {
			return err
		}
		touched, err := updateAdminPermissionsForUserInTx(c, tx, cleanUser.Id, cleanUser.Role, user.AdminPermissions)
		authzTouched = touched
		return err
	}); err != nil {
		if errors.Is(err, model.ErrUserLimitReached) {
			common.ApiErrorI18n(c, i18n.MsgUserLimitReached)
			return
		}
		common.ApiError(c, err)
		return
	}
	if authzTouched {
		if err := authz.ReloadPolicy(); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	cleanUser.FinishInsert(0)

	auditParams["username"] = cleanUser.Username
	recordManageAuditFor(c, cleanUser.Id, "user.create", auditParams)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func updateAdminPermissionsForUserInTx(c *gin.Context, tx *gorm.DB, userID int, userRole int, permissions map[string]map[string]bool) (bool, error) {
	if permissions == nil {
		if userRole < common.RoleAdminUser && c.GetInt("role") == common.RoleRootUser {
			return true, authz.ClearUserAuthorizationInTx(tx, userID)
		}
		return false, nil
	}
	if c.GetInt("role") != common.RoleRootUser {
		return false, fmt.Errorf("only root can update admin permissions")
	}
	if userRole < common.RoleAdminUser {
		return true, authz.ClearUserAuthorizationInTx(tx, userID)
	}
	return true, authz.SetUserPermissionsInTx(tx, userID, permissions)
}

type ManageRequest struct {
	Id     int    `json:"id"`
	Action string `json:"action"`
	Value  int    `json:"value"`
	Mode   string `json:"mode"`
}

// ManageUser Only admin user can do this
func ManageUser(c *gin.Context) {
	var req ManageRequest
	err := common.DecodeJson(c.Request.Body, &req)

	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if req.Action == "add_quota" {
		manageUserQuota(c, req)
		return
	}
	user := model.User{
		Id: req.Id,
	}
	// Fill attributes
	model.DB.Unscoped().Where(&user).First(&user)
	if user.Id == 0 {
		common.ApiErrorI18n(c, i18n.MsgUserNotExists)
		return
	}
	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, user.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionHigherLevel)
		return
	}
	switch req.Action {
	case "disable":
		user.Status = common.UserStatusDisabled
		if user.Role == common.RoleRootUser {
			common.ApiErrorI18n(c, i18n.MsgUserCannotDisableRootUser)
			return
		}
	case "enable":
		user.Status = common.UserStatusEnabled
	case "delete":
		if user.Role == common.RoleRootUser {
			common.ApiErrorI18n(c, i18n.MsgUserCannotDeleteRootUser)
			return
		}
		authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserDelete, service.AdminUserContext{UserID: user.Id})
		if authorization == nil {
			return
		}
		revokedAccessTokens, err := user.Delete()
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		// 删除用户后，强制清理 Redis 中所有该用户令牌的缓存，
		// 避免已缓存的令牌在 TTL 过期前仍能通过 TokenAuth 校验。
		if err := model.InvalidateUserTokensCache(user.Id); err != nil {
			common.SysLog(fmt.Sprintf("failed to invalidate tokens cache for user %d: %s", user.Id, err.Error()))
		}
		recordManageAuditFor(c, user.Id, "user.manage", map[string]any{
			"action":                req.Action,
			"username":              user.Username,
			"id":                    user.Id,
			"verification_method":   authorization.Method,
			"revoked_access_tokens": revokedAccessTokens,
		})
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
		})
		return
	case "promote":
		if myRole != common.RoleRootUser {
			common.ApiErrorI18n(c, i18n.MsgUserAdminCannotPromote)
			return
		}
		if user.Role >= common.RoleAdminUser {
			common.ApiErrorI18n(c, i18n.MsgUserAlreadyAdmin)
			return
		}
		user.Role = common.RoleAdminUser
	case "demote":
		if user.Role == common.RoleRootUser {
			common.ApiErrorI18n(c, i18n.MsgUserCannotDemoteRootUser)
			return
		}
		if user.Role == common.RoleCommonUser {
			common.ApiErrorI18n(c, i18n.MsgUserAlreadyCommon)
			return
		}
		user.Role = common.RoleCommonUser
	case "activate":
		// 管理端手动激活账号（激活制下的待激活临时账号）。幂等。
		if err := model.ActivateUserById(user.Id); err != nil {
			common.ApiError(c, err)
			return
		}
		recordManageAuditFor(c, user.Id, "user.manage", map[string]any{
			"action":   req.Action,
			"username": user.Username,
			"id":       user.Id,
		})
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
		})
		return
	default:
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	authorization := requireAdminUserProof(c, service.VerificationScopeAdminUserManage, service.AdminUserManageContext{UserID: user.Id, Action: req.Action})
	if authorization == nil {
		return
	}
	if req.Action == "demote" {
		if err := model.DB.Transaction(func(tx *gorm.DB) error {
			if err := user.UpdateWithTx(tx, false); err != nil {
				return err
			}
			return authz.ClearUserAuthorizationInTx(tx, user.Id)
		}); err != nil {
			common.ApiError(c, err)
			return
		}
		if err := authz.ReloadPolicy(); err != nil {
			common.ApiError(c, err)
			return
		}
		if err := model.PublishUserAuthCache(user.Id); err != nil {
			common.ApiError(c, err)
			return
		}
		if _, err := model.RevokeAllUserSessions(user.Id, "admin_demote"); err != nil {
			common.ApiError(c, err)
			return
		}
	} else {
		if err := user.Update(false); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	// Update/UpdateWithTx has already published the new user hash and revoked
	// browser sessions exactly once. Only PAT/relay token caches still need an
	// explicit invalidation; deleting the user hash here would discard the
	// freshly published auth-version floor.
	if err := model.InvalidateUserTokensCache(user.Id); err != nil {
		common.SysLog(fmt.Sprintf("failed to invalidate tokens cache for user %d: %s", user.Id, err.Error()))
	}
	if req.Action == "disable" || req.Action == "enable" {
		statusText := "已启用"
		if req.Action == "disable" {
			statusText = "已停用"
		}
		notifyUserStatusChanged(c, user.Id, statusText)
	}
	recordManageAuditFor(c, user.Id, "user.manage", map[string]any{
		"action":              req.Action,
		"username":            user.Username,
		"id":                  user.Id,
		"verification_method": authorization.Method,
	})
	clearUser := model.User{
		Role:   user.Role,
		Status: user.Status,
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    clearUser,
	})
	return
}

type topUpRequest struct {
	Key string `json:"key"`
}

var topUpLocks sync.Map
var topUpCreateLock sync.Mutex

type topUpTryLock struct {
	ch chan struct{}
}

func newTopUpTryLock() *topUpTryLock {
	return &topUpTryLock{ch: make(chan struct{}, 1)}
}

func (l *topUpTryLock) TryLock() bool {
	select {
	case l.ch <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l *topUpTryLock) Unlock() {
	select {
	case <-l.ch:
	default:
	}
}

func getTopUpLock(userID int) *topUpTryLock {
	if v, ok := topUpLocks.Load(userID); ok {
		return v.(*topUpTryLock)
	}
	topUpCreateLock.Lock()
	defer topUpCreateLock.Unlock()
	if v, ok := topUpLocks.Load(userID); ok {
		return v.(*topUpTryLock)
	}
	l := newTopUpTryLock()
	topUpLocks.Store(userID, l)
	return l
}

func TopUp(c *gin.Context) {
	id := c.GetInt("id")
	lock := getTopUpLock(id)
	if !lock.TryLock() {
		common.ApiErrorI18n(c, i18n.MsgUserTopUpProcessing)
		return
	}
	defer lock.Unlock()
	req := topUpRequest{}
	err := c.ShouldBindJSON(&req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	quota, err := model.Redeem(req.Key, id)
	if err != nil {
		// 透出细分原因：兑换码为 32 位 UUID 不可枚举，攻击者无法借错误类型探测/枚举
		// 有效码，防探测价值低；与注册邀请码的透出行为保持一致，提示对用户更友好。
		switch {
		case errors.Is(err, model.ErrRedemptionInvalid):
			common.ApiErrorI18n(c, i18n.MsgRedemptionInvalid)
		case errors.Is(err, model.ErrRedemptionUsed):
			common.ApiErrorI18n(c, i18n.MsgRedemptionUsed)
		case errors.Is(err, model.ErrRedemptionDisabled):
			common.ApiErrorI18n(c, i18n.MsgRedemptionDisabled)
		case errors.Is(err, model.ErrRedemptionExpired):
			common.ApiErrorI18n(c, i18n.MsgRedemptionExpired)
		case errors.Is(err, model.ErrRedemptionTypeMismatch):
			common.ApiErrorI18n(c, i18n.MsgRedemptionTypeMismatch)
		default:
			common.ApiErrorI18n(c, i18n.MsgRedeemFailed)
		}
		logger.LogError(c, fmt.Sprintf("failed to redeem key %s for user %d: %s", req.Key, id, err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    quota,
	})
}

type UpdateUserSettingRequest struct {
	QuotaWarningType                 string              `json:"notify_type"`
	QuotaWarningTypes                []string            `json:"notify_types"`
	NotifyMatrix                     map[string][]string `json:"notify_matrix,omitempty"`
	QuotaWarningThreshold            float64             `json:"quota_warning_threshold"`
	QuotaWarningEnabled              *bool               `json:"quota_warning_enabled,omitempty"`
	WebhookUrl                       string              `json:"webhook_url,omitempty"`
	WebhookSecret                    string              `json:"webhook_secret,omitempty"`
	NotificationEmail                string              `json:"notification_email,omitempty"`
	BarkUrl                          string              `json:"bark_url,omitempty"`
	GotifyUrl                        string              `json:"gotify_url,omitempty"`
	GotifyToken                      string              `json:"gotify_token,omitempty"`
	GotifyPriority                   int                 `json:"gotify_priority,omitempty"`
	UpstreamModelUpdateNotifyEnabled *bool               `json:"upstream_model_update_notify_enabled,omitempty"`
	ChannelNotifyEnabled             *bool               `json:"channel_notify_enabled,omitempty"`
	AcceptUnsetModelRatioModel       bool                `json:"accept_unset_model_ratio_model"`
	RecordIpLog                      bool                `json:"record_ip_log"`
}

func UpdateUserSetting(c *gin.Context) {
	var req UpdateUserSettingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	// 通知方式可多选（累加投递）：新前端传 notify_types；旧前端只传 notify_type，
	// 兜底成单元素列表，行为与以前一致。
	requestedTypes := req.QuotaWarningTypes
	if len(requestedTypes) == 0 && req.QuotaWarningType != "" {
		requestedTypes = []string{req.QuotaWarningType}
	}
	notifyTypes := make([]string, 0, len(requestedTypes))
	selected := make(map[string]bool, len(requestedTypes))
	for _, typ := range requestedTypes {
		if !dto.IsValidNotifyType(typ) {
			common.ApiErrorI18n(c, i18n.MsgSettingInvalidType)
			return
		}
		if selected[typ] {
			continue
		}
		selected[typ] = true
		notifyTypes = append(notifyTypes, typ)
	}
	if len(notifyTypes) == 0 {
		common.ApiErrorI18n(c, i18n.MsgSettingInvalidType)
		return
	}
	// 站内消息不可关闭：请求里没有也补回来，与 dto.EffectiveNotifyTypes 同口径
	if !selected[dto.NotifyTypeWeb] {
		selected[dto.NotifyTypeWeb] = true
		notifyTypes = append(notifyTypes, dto.NotifyTypeWeb)
	}

	// 类型 × 渠道矩阵：未知类型直接丢弃（上游删过类型时不让它留在设置里），站内列强制保留
	notifyMatrix := make(map[string][]string, len(req.NotifyMatrix))
	for typ, list := range req.NotifyMatrix {
		category := dto.NotifyCategory(strings.TrimSpace(typ))
		if _, ok := notification_setting.DescriptorFor(category); !ok {
			continue
		}
		picked := make(map[string]bool, len(list))
		channels := make([]string, 0, len(list)+1)
		for _, channel := range list {
			if !dto.IsValidNotifyType(channel) || picked[channel] {
				continue
			}
			picked[channel] = true
			channels = append(channels, channel)
		}
		if !picked[dto.NotifyTypeWeb] {
			channels = append(channels, dto.NotifyTypeWeb)
		}
		notifyMatrix[category] = channels
	}

	// 验证预警阈值，0 表示使用系统默认阈值
	if req.QuotaWarningThreshold < 0 {
		common.ApiErrorT(c, "Reminder threshold cannot be negative")
		return
	}

	// 如果是webhook类型,验证webhook地址
	if selected[dto.NotifyTypeWebhook] {
		if req.WebhookUrl == "" {
			common.ApiErrorI18n(c, i18n.MsgSettingWebhookEmpty)
			return
		}
		// 验证URL格式
		if _, err := url.ParseRequestURI(req.WebhookUrl); err != nil {
			common.ApiErrorI18n(c, i18n.MsgSettingWebhookInvalid)
			return
		}
	}

	// 如果是邮件类型，验证邮箱地址
	if selected[dto.NotifyTypeEmail] && req.NotificationEmail != "" {
		// 验证邮箱格式
		if !strings.Contains(req.NotificationEmail, "@") {
			common.ApiErrorI18n(c, i18n.MsgSettingEmailInvalid)
			return
		}
	}

	// 如果是Bark类型，验证Bark URL
	if selected[dto.NotifyTypeBark] {
		if req.BarkUrl == "" {
			common.ApiErrorI18n(c, i18n.MsgSettingBarkUrlEmpty)
			return
		}
		// 验证URL格式
		if _, err := url.ParseRequestURI(req.BarkUrl); err != nil {
			common.ApiErrorI18n(c, i18n.MsgSettingBarkUrlInvalid)
			return
		}
		// 检查是否是HTTP或HTTPS
		if !strings.HasPrefix(req.BarkUrl, "https://") && !strings.HasPrefix(req.BarkUrl, "http://") {
			common.ApiErrorI18n(c, i18n.MsgSettingUrlMustHttp)
			return
		}
	}

	// 如果是Gotify类型，验证Gotify URL和Token
	if selected[dto.NotifyTypeGotify] {
		if req.GotifyUrl == "" {
			common.ApiErrorI18n(c, i18n.MsgSettingGotifyUrlEmpty)
			return
		}
		if req.GotifyToken == "" {
			common.ApiErrorI18n(c, i18n.MsgSettingGotifyTokenEmpty)
			return
		}
		// 验证URL格式
		if _, err := url.ParseRequestURI(req.GotifyUrl); err != nil {
			common.ApiErrorI18n(c, i18n.MsgSettingGotifyUrlInvalid)
			return
		}
		// 检查是否是HTTP或HTTPS
		if !strings.HasPrefix(req.GotifyUrl, "https://") && !strings.HasPrefix(req.GotifyUrl, "http://") {
			common.ApiErrorI18n(c, i18n.MsgSettingUrlMustHttp)
			return
		}
	}

	userId := c.GetInt("id")
	user, err := model.GetUserById(userId, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	// 从已保存的设置出发，语言、侧边栏、扣费策略等不由此表单管理的字段保持不变；
	// 请求未携带的开关也保持原值
	existingSettings := user.GetSetting()
	settings := existingSettings
	settings.NotifyType = req.QuotaWarningType
	settings.QuotaWarningThreshold = req.QuotaWarningThreshold
	settings.AcceptUnsetRatioModel = req.AcceptUnsetModelRatioModel
	settings.RecordIpLog = req.RecordIpLog
	if req.QuotaWarningEnabled != nil {
		settings.QuotaWarningEnabled = req.QuotaWarningEnabled
	}
	settings.NotifyTypes = notifyTypes
	settings.NotifyMatrix = notifyMatrix
	if user.Role >= common.RoleAdminUser {
		if req.UpstreamModelUpdateNotifyEnabled != nil {
			settings.UpstreamModelUpdateNotifyEnabled = *req.UpstreamModelUpdateNotifyEnabled
		}
		if req.ChannelNotifyEnabled != nil {
			settings.ChannelNotifyEnabled = req.ChannelNotifyEnabled
		}
	}

	// 只保留所选通知方式的配置，其他方式的配置清空
	settings.WebhookUrl, settings.WebhookSecret = "", ""
	settings.NotificationEmail = ""
	settings.BarkUrl = ""
	settings.GotifyUrl, settings.GotifyToken, settings.GotifyPriority = "", "", 0
	if selected[dto.NotifyTypeWebhook] {
		settings.WebhookUrl = req.WebhookUrl
		if req.WebhookSecret != "" {
			settings.WebhookSecret = req.WebhookSecret
		}
	}
	if selected[dto.NotifyTypeEmail] && req.NotificationEmail != "" {
		settings.NotificationEmail = req.NotificationEmail
	}
	if selected[dto.NotifyTypeBark] {
		settings.BarkUrl = req.BarkUrl
	}
	if selected[dto.NotifyTypeGotify] {
		settings.GotifyUrl = req.GotifyUrl
		settings.GotifyToken = req.GotifyToken
		// Gotify优先级范围0-10，超出范围则使用默认值5
		if req.GotifyPriority < 0 || req.GotifyPriority > 10 {
			settings.GotifyPriority = 5
		} else {
			settings.GotifyPriority = req.GotifyPriority
		}
	}

	// 管理员偏好策略：强开的偏好强制为 true；禁止修改的保持当前值，
	// 用户提交的值不会改变这两类偏好。
	if common.PreferenceForceOn(common.PreferenceKeyAcceptUnsetModelRatioModel) {
		settings.AcceptUnsetRatioModel = true
	} else if common.PreferenceLocked(common.PreferenceKeyAcceptUnsetModelRatioModel) {
		settings.AcceptUnsetRatioModel = existingSettings.AcceptUnsetRatioModel
	}
	if common.PreferenceForceOn(common.PreferenceKeyRecordIpLog) {
		settings.RecordIpLog = true
	} else if common.PreferenceLocked(common.PreferenceKeyRecordIpLog) {
		settings.RecordIpLog = existingSettings.RecordIpLog
	}
	if common.PreferenceForceOn(common.PreferenceKeyUpstreamModelUpdateNotify) {
		settings.UpstreamModelUpdateNotifyEnabled = true
	} else if common.PreferenceLocked(common.PreferenceKeyUpstreamModelUpdateNotify) {
		settings.UpstreamModelUpdateNotifyEnabled = existingSettings.UpstreamModelUpdateNotifyEnabled
	}

	// 更新用户设置
	if err := model.UpdateUserSetting(user.Id, settings); err != nil {
		common.ApiErrorI18n(c, i18n.MsgUpdateFailed)
		return
	}

	common.ApiSuccessI18n(c, i18n.MsgSettingSaved, nil)
}

// validApiLabelPrefix 校验管理员自定义的专属域前缀：小写字母/数字/连字符，3-32 位。
func validApiLabelPrefix(label string) bool {
	if len(label) < 3 || len(label) > 32 {
		return false
	}
	if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-':
		default:
			return false
		}
	}
	return true
}
