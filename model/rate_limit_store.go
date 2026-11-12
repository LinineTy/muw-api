// @muw-owned
package model

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"

	"gorm.io/gorm"
)

// 限速的读取与缓存。
// 口径：一次请求命中的**每一条限速各自判定**（各自计数、各自窗口），任一超限即 429 ——
// 这等价于"同一指标取最严"，同时允许不同长度的窗口并存。
// 计数分两类：**全站共享桶**（模型 / 渠道 / 渠道 × 模型 / 渠道 × 模型组，保护上游）与
// **用户侧**（用户 / 用户组 / 模型组 / 用户 × …，每个用户各自一个桶）。
// 判定时机决定哪些维度能用：用户与分组在选路前已知（UserRateLimitRules），
// 渠道要选完渠道、模型要解析完请求才知道（GatewayRateLimitRules）。
//
// 维度与老的对应关系：
//   user（user_id=0）  ← 原"模型请求速率限制"（对所有人生效的默认额度）
//   user_group         ← 原"分组限速"（按 token / 用户组名）
//   其余维度 = 本层新加的；`user_channel` 原先指"用户 ×(渠道 × 模型)"，已改名
//   `user_channel_model`（迁移 261015 搬过存量行），腾出的名字给"用户 × 渠道"。

var (
	rateLimitCacheLock sync.RWMutex
	rateLimitRows      []RateLimit
	modelGroupNameById map[int]string
)

// RateLimitRule 一条命中的限速档，已解析成可直接计数的形式。
type RateLimitRule struct {
	Scope         string
	Target        string // 人类可读的对象说明（429 文案用）
	Key           string // 计数键：用户侧含 userId（各自计数），渠道侧不含（全站共享）
	Rpm           int
	Qps           int
	WindowSeconds int64
	WindowTotal   int
	WindowSuccess int
	Concurrency   int
	// ChannelScoped 这条档的桶是不是按渠道分开算的（计数键里含渠道 id）。
	// 是的话超限只说明"这一条渠道满了"，换一条渠道就是另一个桶，值得换路重试。
	ChannelScoped bool
}

// HasAny 这条档是否真的配了指标（全 0 = 空档，跳过）。
func (r RateLimitRule) HasAny() bool {
	return r.Rpm > 0 || r.Qps > 0 || r.Concurrency > 0 ||
		(r.WindowSeconds > 0 && (r.WindowTotal > 0 || r.WindowSuccess > 0))
}

// RefreshRateLimitCache 重建限速缓存。启动时与任何一次改动后调用。
func RefreshRateLimitCache() error {
	if DB == nil || !DB.Migrator().HasTable(&RateLimit{}) {
		return nil
	}
	var rows []RateLimit
	if err := DB.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return err
	}
	var groups []ModelGroup
	if DB.Migrator().HasTable(&ModelGroup{}) {
		if err := DB.Find(&groups).Error; err != nil {
			return err
		}
	}
	byId := make(map[int]string, len(groups))
	for _, g := range groups {
		byId[g.Id] = g.Name
	}
	rateLimitCacheLock.Lock()
	rateLimitRows, modelGroupNameById = rows, byId
	rateLimitCacheLock.Unlock()
	return nil
}

// UserRateLimitRules 用户侧命中的限速档：全部用户 / 用户组 / 用户 / 模型组 / 用户 × 模型组。
// userGroup 是本次请求实际使用的分组串（与模型组同名时命中模型组那两档）。
func UserRateLimitRules(userId int, userGroup string) []RateLimitRule {
	if userId <= 0 {
		return nil
	}
	rateLimitCacheLock.RLock()
	defer rateLimitCacheLock.RUnlock()
	out := make([]RateLimitRule, 0, 4)
	for _, r := range rateLimitRows {
		switch r.Scope {
		case RateLimitScopeUser:
			if r.UserId != 0 && r.UserId != userId {
				continue
			}
			target := fmt.Sprintf("用户 #%d", userId)
			if r.UserId == 0 {
				target = "全部用户"
			}
			out = append(out, ruleOf(r, "MGRLU", strconv.Itoa(userId), target))
		case RateLimitScopeUserGroup:
			if r.GroupName == "" || r.GroupName != userGroup {
				continue
			}
			out = append(out, ruleOf(r, "MGRLG", strconv.Itoa(userId)+"\x00"+r.GroupName, "用户组 "+r.GroupName))
		case RateLimitScopeModelGroup:
			name, ok := modelGroupNameById[r.ModelGroupId]
			if !ok || name != userGroup {
				continue
			}
			out = append(out, ruleOf(r, "MGRLM", strconv.Itoa(userId)+"\x00"+name, "模型组 "+name))
		case RateLimitScopeUserModelGroup:
			name, ok := modelGroupNameById[r.ModelGroupId]
			if !ok || r.UserId != userId || name != userGroup {
				continue
			}
			out = append(out, ruleOf(r, "MGRLUM", strconv.Itoa(userId)+"\x00"+name, "模型组 "+name))
		}
	}
	return out
}

// GatewayRateLimitRules 选完渠道后要判的档：模型 / 渠道 / 渠道 × 模型 / 渠道 × 模型组
// （全站共享桶，保护上游）与 用户 × 模型 / 用户 × 渠道 / 用户 × 渠道 × 模型（按用户各自算，
// 在该用户默认之上再加一层更严的）。
// modelName / groupName 为空表示这次请求没有这一维，依赖它的档自然不命中。
func GatewayRateLimitRules(userId, channelId int, modelName, groupName string) []RateLimitRule {
	rateLimitCacheLock.RLock()
	defer rateLimitCacheLock.RUnlock()
	out := make([]RateLimitRule, 0, 6)
	for _, r := range rateLimitRows {
		switch r.Scope {
		case RateLimitScopeModel:
			if modelName == "" || r.ModelName != modelName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLM2", modelName, "模型 "+modelName))
		case RateLimitScopeChannel:
			if channelId <= 0 || r.ChannelId != channelId {
				continue
			}
			out = append(out, ruleOf(r, "MGRLCH", strconv.Itoa(channelId),
				fmt.Sprintf("渠道 #%d", channelId)))
		case RateLimitScopeChannelModel:
			if channelId <= 0 || modelName == "" || r.ChannelId != channelId || r.ModelName != modelName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLC", strconv.Itoa(channelId)+"\x00"+modelName,
				fmt.Sprintf("渠道 #%d 的 %s", channelId, modelName)))
		case RateLimitScopeChannelModelGroup:
			name, ok := modelGroupNameById[r.ModelGroupId]
			if channelId <= 0 || !ok || groupName == "" || r.ChannelId != channelId || name != groupName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLCMG", strconv.Itoa(channelId)+"\x00"+name,
				fmt.Sprintf("渠道 #%d 的模型组 %s", channelId, name)))
		case RateLimitScopeUserModel:
			if userId <= 0 || modelName == "" || r.UserId != userId || r.ModelName != modelName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLUM2", strconv.Itoa(userId)+"\x00"+modelName,
				fmt.Sprintf("用户 #%d 的 %s", userId, modelName)))
		case RateLimitScopeUserChannel:
			if userId <= 0 || channelId <= 0 || r.UserId != userId || r.ChannelId != channelId {
				continue
			}
			out = append(out, ruleOf(r, "MGRLUC2", strconv.Itoa(userId)+"\x00"+strconv.Itoa(channelId),
				fmt.Sprintf("用户 #%d 在渠道 #%d", userId, channelId)))
		case RateLimitScopeUserChannelModel:
			if userId <= 0 || channelId <= 0 || modelName == "" ||
				r.UserId != userId || r.ChannelId != channelId || r.ModelName != modelName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLUC", strconv.Itoa(userId)+"\x00"+strconv.Itoa(channelId)+"\x00"+modelName,
				fmt.Sprintf("用户 #%d 在渠道 #%d 的 %s", userId, channelId, modelName)))
		}
	}
	return out
}

// rateLimitScopeIsChannelScoped 桶只影响一条渠道（或一个账户）的档：渠道 / 渠道 × 模型 /
// 渠道 × 模型组 / 用户 × 渠道 / 用户 × 渠道 × 模型 / 账户 / 账户 × 模型。
// 这些档超限只说明"这一条路满了"，换一条渠道或换一个账户就是另一个桶，值得重试。
func rateLimitScopeIsChannelScoped(scope string) bool {
	switch scope {
	case RateLimitScopeChannel, RateLimitScopeChannelModel, RateLimitScopeChannelModelGroup,
		RateLimitScopeUserChannel, RateLimitScopeUserChannelModel,
		RateLimitScopeAccount, RateLimitScopeAccountModel:
		return true
	}
	return false
}

func ruleOf(r RateLimit, mark, key, target string) RateLimitRule {
	return RateLimitRule{
		Scope:         r.Scope,
		Target:        target,
		Key:           mark + ":" + key,
		Rpm:           r.Rpm,
		Qps:           r.Qps,
		WindowSeconds: int64(r.WindowSeconds),
		WindowTotal:   r.WindowTotal,
		WindowSuccess: r.WindowSuccess,
		Concurrency:   r.Concurrency,
		ChannelScoped: rateLimitScopeIsChannelScoped(r.Scope),
	}
}

// ── 管理面 CRUD ──────────────────────────────────────────────

func ListRateLimits(scope string) ([]RateLimit, error) {
	q := DB.Order("id asc")
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	var rows []RateLimit
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	fillRateLimitNames(rows)
	return rows, nil
}

// fillRateLimitNames 给列表补上渠道名 / 用户名（只用于展示"这条限的是谁"）。
func fillRateLimitNames(rows []RateLimit) {
	if DB == nil || len(rows) == 0 {
		return
	}
	channelIds := map[int]bool{}
	userIds := map[int]bool{}
	accountIds := map[int]bool{}
	for _, r := range rows {
		if r.ChannelId > 0 {
			channelIds[r.ChannelId] = true
		}
		if r.UserId > 0 {
			userIds[r.UserId] = true
		}
		if r.AccountId > 0 {
			accountIds[r.AccountId] = true
		}
	}
	if len(channelIds) > 0 && DB.Migrator().HasTable(&Channel{}) {
		var channels []Channel
		if err := DB.Where("id in ?", rateLimitIdsOf(channelIds)).Find(&channels).Error; err == nil {
			byId := make(map[int]string, len(channels))
			for _, c := range channels {
				byId[c.Id] = c.Name
			}
			for i := range rows {
				rows[i].ChannelName = byId[rows[i].ChannelId]
			}
		}
	}
	if len(accountIds) > 0 && DB.Migrator().HasTable(&Account{}) {
		var accounts []Account
		if err := DB.Where("id in ?", rateLimitIdsOf(accountIds)).Find(&accounts).Error; err == nil {
			byId := make(map[int]string, len(accounts))
			for _, a := range accounts {
				byId[a.Id] = a.Name
			}
			for i := range rows {
				rows[i].AccountName = byId[rows[i].AccountId]
			}
		}
	}
	if len(userIds) > 0 && DB.Migrator().HasTable(&User{}) {
		var users []User
		if err := DB.Where("id in ?", rateLimitIdsOf(userIds)).Find(&users).Error; err == nil {
			byId := make(map[int]string, len(users))
			for _, u := range users {
				byId[u.Id] = u.Username
			}
			for i := range rows {
				rows[i].UserName = byId[rows[i].UserId]
			}
		}
	}
}

func rateLimitIdsOf(set map[int]bool) []int {
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	return ids
}

// rateLimitScopeSpec 一个维度用哪些限定字段：false 的字段保存时清零（免得列表里显示出
// 一串与这条限速无关的目标）；optionalUser 只给 user 维度用 —— 那里 user_id=0 表示"全部用户"。
type rateLimitScopeSpec struct {
	user         bool
	optionalUser bool
	channel      bool
	account      bool
	model        bool
	modelGroup   bool
	groupName    bool
}

var rateLimitScopeSpecs = map[string]rateLimitScopeSpec{
	RateLimitScopeModel:             {model: true},
	RateLimitScopeChannel:           {channel: true},
	RateLimitScopeChannelModel:      {channel: true, model: true},
	RateLimitScopeChannelModelGroup: {channel: true, modelGroup: true},
	RateLimitScopeAccount:           {account: true},
	RateLimitScopeAccountModel:      {account: true, model: true},
	RateLimitScopeUser:              {user: true, optionalUser: true},
	RateLimitScopeUserGroup:         {groupName: true},
	RateLimitScopeModelGroup:        {modelGroup: true},
	RateLimitScopeUserModelGroup:    {user: true, modelGroup: true},
	RateLimitScopeUserModel:         {user: true, model: true},
	RateLimitScopeUserChannel:       {user: true, channel: true},
	RateLimitScopeUserChannelModel:  {user: true, channel: true, model: true},
}

// normalizeRateLimitScope 按维度清掉无关字段、校验必填字段。
func normalizeRateLimitScope(in *RateLimit, spec rateLimitScopeSpec) error {
	missing := make([]string, 0, 3)
	if spec.user {
		if !spec.optionalUser && in.UserId <= 0 {
			missing = append(missing, "用户")
		}
	} else {
		in.UserId = 0
	}
	if spec.channel {
		if in.ChannelId <= 0 {
			missing = append(missing, "渠道")
		}
	} else {
		in.ChannelId = 0
	}
	if spec.account {
		if in.AccountId <= 0 {
			missing = append(missing, "账户")
		}
	} else {
		in.AccountId = 0
	}
	if spec.model {
		if in.ModelName == "" {
			missing = append(missing, "模型")
		}
	} else {
		in.ModelName = ""
	}
	if spec.modelGroup {
		if in.ModelGroupId <= 0 {
			missing = append(missing, "模型组")
		}
	} else {
		in.ModelGroupId = 0
	}
	if spec.groupName {
		if in.GroupName == "" {
			missing = append(missing, "用户组")
		}
	} else {
		in.GroupName = ""
	}
	if len(missing) > 0 {
		return fmt.Errorf("限速必须指定%s", strings.Join(missing, "、"))
	}
	return nil
}

func SaveRateLimit(in RateLimit) (RateLimit, error) {
	spec, ok := rateLimitScopeSpecs[in.Scope]
	if !ok {
		return in, fmt.Errorf("未知的限速维度: %q", in.Scope)
	}
	in.ModelName = strings.TrimSpace(in.ModelName)
	in.GroupName = strings.TrimSpace(in.GroupName)
	if err := normalizeRateLimitScope(&in, spec); err != nil {
		return in, err
	}
	if in.UserId < 0 || in.ChannelId < 0 || in.AccountId < 0 || in.ModelGroupId < 0 ||
		in.Rpm < 0 || in.Qps < 0 || in.WindowSeconds < 0 || in.WindowTotal < 0 || in.WindowSuccess < 0 ||
		in.Concurrency < 0 {
		return in, fmt.Errorf("限速取值不能为负数")
	}
	if in.Id <= 0 {
		if dupId, err := findDuplicateRateLimit(in); err != nil {
			return in, err
		} else if dupId > 0 {
			return in, fmt.Errorf("已有一条同维度同目标的限速（#%d），改那条就行", dupId)
		}
		if err := DB.Create(&in).Error; err != nil {
			return in, err
		}
	} else {
		var cur RateLimit
		if err := DB.First(&cur, in.Id).Error; err != nil {
			return in, err
		}
		cur.Scope, cur.ModelGroupId, cur.GroupName = in.Scope, in.ModelGroupId, in.GroupName
		cur.ChannelId, cur.ModelName, cur.UserId = in.ChannelId, in.ModelName, in.UserId
		cur.AccountId = in.AccountId
		cur.Rpm, cur.Qps = in.Rpm, in.Qps
		cur.WindowSeconds, cur.WindowTotal, cur.WindowSuccess = in.WindowSeconds, in.WindowTotal, in.WindowSuccess
		cur.Concurrency = in.Concurrency
		cur.Enabled = in.Enabled
		if err := DB.Save(&cur).Error; err != nil {
			return cur, err
		}
		in = cur
	}
	if err := RefreshRateLimitCache(); err != nil {
		return in, err
	}
	return in, nil
}

// AccountRateLimitRules 账户级限速：该账户的所有渠道合计一个桶（account），
// 或该账户在某模型上一个桶（account_model）。账户是凭证与额度所在，同一账户被多条
// 渠道绑定时，各渠道自己的上限相加并不等于上游按账户计算的真实上限。
func AccountRateLimitRules(accountId int, modelName string) []RateLimitRule {
	if accountId <= 0 {
		return nil
	}
	rateLimitCacheLock.RLock()
	defer rateLimitCacheLock.RUnlock()
	out := make([]RateLimitRule, 0, 2)
	for _, r := range rateLimitRows {
		switch r.Scope {
		case RateLimitScopeAccount:
			if r.AccountId != accountId {
				continue
			}
			out = append(out, ruleOf(r, "MGRLAC", strconv.Itoa(accountId),
				fmt.Sprintf("账户 #%d", accountId)))
		case RateLimitScopeAccountModel:
			if modelName == "" || r.AccountId != accountId || r.ModelName != modelName {
				continue
			}
			out = append(out, ruleOf(r, "MGRLACM", strconv.Itoa(accountId)+"\x00"+modelName,
				fmt.Sprintf("账户 #%d 的 %s", accountId, modelName)))
		}
	}
	return out
}

// rateLimitDedupeKey 一条限速"限的是谁"的键（只取该维度有意义的字段）。
func rateLimitDedupeKey(r RateLimit) (string, error) {
	switch r.Scope {
	case RateLimitScopeModel:
		return fmt.Sprintf("model|%s", r.ModelName), nil
	case RateLimitScopeChannel:
		return fmt.Sprintf("channel|%d", r.ChannelId), nil
	case RateLimitScopeChannelModel:
		return fmt.Sprintf("channel_model|%d|%s", r.ChannelId, r.ModelName), nil
	case RateLimitScopeChannelModelGroup:
		return fmt.Sprintf("channel_model_group|%d|%d", r.ChannelId, r.ModelGroupId), nil
	case RateLimitScopeAccount:
		return fmt.Sprintf("account|%d", r.AccountId), nil
	case RateLimitScopeAccountModel:
		return fmt.Sprintf("account_model|%d|%s", r.AccountId, r.ModelName), nil
	case RateLimitScopeUser:
		return fmt.Sprintf("user|%d", r.UserId), nil
	case RateLimitScopeUserGroup:
		return fmt.Sprintf("user_group|%s", r.GroupName), nil
	case RateLimitScopeModelGroup:
		return fmt.Sprintf("model_group|%d", r.ModelGroupId), nil
	case RateLimitScopeUserModelGroup:
		return fmt.Sprintf("user_model_group|%d|%d", r.UserId, r.ModelGroupId), nil
	case RateLimitScopeUserModel:
		return fmt.Sprintf("user_model|%d|%s", r.UserId, r.ModelName), nil
	case RateLimitScopeUserChannel:
		return fmt.Sprintf("user_channel|%d|%d", r.UserId, r.ChannelId), nil
	case RateLimitScopeUserChannelModel:
		return fmt.Sprintf("user_channel_model|%d|%d|%s", r.UserId, r.ChannelId, r.ModelName), nil
	}
	return "", fmt.Errorf("未知的限速维度: %q", r.Scope)
}

// findDuplicateRateLimit 找同维度同目标的那条。重复配置不是"两条各自判定"那么轻：
// 两条会编成同一个计数键，每次请求被扣两格 —— 实际额度直接减半。
func findDuplicateRateLimit(in RateLimit) (int, error) {
	key, err := rateLimitDedupeKey(in)
	if err != nil {
		return 0, err
	}
	var rows []RateLimit
	if err := DB.Where("scope = ?", in.Scope).Find(&rows).Error; err != nil {
		return 0, err
	}
	for _, r := range rows {
		if in.Id > 0 && r.Id == in.Id {
			continue
		}
		other, err := rateLimitDedupeKey(r)
		if err != nil {
			continue
		}
		if other == key {
			return r.Id, nil
		}
	}
	return 0, nil
}

func DeleteRateLimit(id int) error {
	if err := DB.Delete(&RateLimit{}, id).Error; err != nil {
		return err
	}
	return RefreshRateLimitCache()
}

// ── 老限速的迁移（一次性）────────────────────────────────────
// 老的两套：全局「模型请求速率限制」（按用户记数、分钟级窗口、总次数 + 成功次数）
// 与「分组限速」（按用户分组覆盖同一组数字）。这里原样搬成新表的通配档与用户组档，
// 搬完把老设置关掉 —— 之后以新表为准，不再两处生效。

func MigrateLegacyRateLimits(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&RateLimit{}) {
		return nil
	}
	if !setting.ModelRequestRateLimitEnabled {
		return nil
	}
	var existing int64
	if err := db.Model(&RateLimit{}).
		Where("scope in ?", []string{RateLimitScopeUser, RateLimitScopeUserGroup}).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	window := setting.ModelRequestRateLimitDurationMinutes * 60
	if window <= 0 {
		window = 60
	}
	created := 0
	if setting.ModelRequestRateLimitCount > 0 || setting.ModelRequestRateLimitSuccessCount > 0 {
		row := RateLimit{
			Scope:         RateLimitScopeUser,
			WindowSeconds: window,
			WindowTotal:   setting.ModelRequestRateLimitCount,
			WindowSuccess: setting.ModelRequestRateLimitSuccessCount,
			Enabled:       true,
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
		created++
	}
	setting.ModelRequestRateLimitMutex.RLock()
	legacy := make(map[string][2]int, len(setting.ModelRequestRateLimitGroup))
	for name, pair := range setting.ModelRequestRateLimitGroup {
		legacy[name] = pair
	}
	setting.ModelRequestRateLimitMutex.RUnlock()
	for name, pair := range legacy {
		row := RateLimit{
			Scope:         RateLimitScopeUserGroup,
			GroupName:     name,
			WindowSeconds: window,
			WindowTotal:   pair[0],
			WindowSuccess: pair[1],
			Enabled:       true,
		}
		if err := db.Create(&row).Error; err != nil {
			common.SysLog(fmt.Sprintf("[rate-limit] 迁移分组限速 %q 失败: %v", name, err))
			continue
		}
		created++
	}
	if created == 0 {
		return nil
	}
	// 搬完即断：老设置关掉，避免两处同时生效。
	if err := UpdateOption("ModelRequestRateLimitEnabled", "false"); err != nil {
		common.SysLog("[rate-limit] 关闭老限速开关失败: " + err.Error())
	}
	if err := UpdateOption("ModelRequestRateLimitGroup", "{}"); err != nil {
		common.SysLog("[rate-limit] 清空老分组限速失败: " + err.Error())
	}
	common.SysLog(fmt.Sprintf("[rate-limit] 老限速已并入新表：%d 条，原设置已关闭", created))
	return nil
}
