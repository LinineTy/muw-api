package controller

import (
	"errors"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func GetAllRedemptions(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.GetAllRedemptions(pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func SearchRedemptions(c *gin.Context) {
	keyword := c.Query("keyword")
	status := c.Query("status")
	pageInfo := common.GetPageQuery(c)
	redemptions, total, err := model.SearchRedemptions(keyword, status, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(redemptions)
	common.ApiSuccess(c, pageInfo)
	return
}

func GetRedemption(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	redemption, err := model.GetRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    redemption,
	})
	return
}

func AddRedemption(c *gin.Context) {
	redemption := model.Redemption{}
	err := c.ShouldBindJSON(&redemption)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if utf8.RuneCountInString(redemption.Name) == 0 || utf8.RuneCountInString(redemption.Name) > 20 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionNameLength)
		return
	}
	if redemption.Count <= 0 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionCountPositive)
		return
	}
	if redemption.Count > 100 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionCountMax)
		return
	}
	if redemption.Type == 0 {
		redemption.Type = common.RedemptionCodeTypeTopup
	}
	if redemption.Type != common.RedemptionCodeTypeTopup && redemption.Type != common.RedemptionCodeTypeInvite {
		common.ApiErrorI18n(c, i18n.MsgRedemptionTypeInvalid)
		return
	}
	if redemption.MaxUses == 0 {
		redemption.MaxUses = 1
	}
	if redemption.MaxUses < 1 || redemption.MaxUses > 1000 {
		common.ApiErrorI18n(c, i18n.MsgRedemptionMaxUsesInvalid)
		return
	}
	if redemption.AssignedUserId < 0 {
		common.ApiError(c, errors.New("invalid assigned user"))
		return
	}
	if utf8.RuneCountInString(redemption.Remark) > 200 {
		common.ApiError(c, errors.New("redemption remark must be at most 200 characters"))
		return
	}
	if redemption.AssignedUserId > 0 {
		// 专属码一人一份：要发多份就建多条。传进来的次数 >1 说明调用方口径不对，直接拒绝，
		// 不在服务端悄悄改小（管理端表单会把 Max Uses 锁在 1）。
		if redemption.MaxUses > 1 {
			common.ApiError(c, errors.New("an assigned code must be single-use"))
			return
		}
		redemption.MaxUses = 1
	}
	if redemption.Type == common.RedemptionCodeTypeInvite {
		// 注册邀请码不携带额度，也不能出现在领取页。
		redemption.Listed = false
	}
	if redemption.Type == common.RedemptionCodeTypeInvite {
		// 注册邀请码是纯门禁，不携带额度。
		redemption.Quota = 0
	} else if redemption.Quota <= 0 {
		// 充值码必须携带正额度。
		common.ApiError(c, errors.New("redemption quota must be positive"))
		return
	} else if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
		common.ApiError(c, err)
		return
	}
	if valid, msg := validateExpiredTime(c, redemption.ExpiredTime); !valid {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
		return
	}
	var keys []string
	for i := 0; i < redemption.Count; i++ {
		key := common.GetUUID()
		cleanRedemption := model.Redemption{
			UserId:      c.GetInt("id"),
			Name:        redemption.Name,
			Key:         key,
			CreatedTime: common.GetTimestamp(),
			Quota:       redemption.Quota,
			Type:        redemption.Type,
			MaxUses:     redemption.MaxUses,
			ExpiredTime: redemption.ExpiredTime,
			// 诱捕标记只对注册邀请码有意义，充值码一律清掉。
			IsTrap:         redemption.IsTrap && redemption.Type == common.RedemptionCodeTypeInvite,
			AssignedUserId: redemption.AssignedUserId,
			Listed:         redemption.Listed,
			Remark:         redemption.Remark,
		}
		err = cleanRedemption.Insert()
		if err != nil {
			common.SysError("failed to insert redemption: " + err.Error())
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": i18n.T(c, i18n.MsgRedemptionCreateFailed),
				"data":    keys,
			})
			return
		}
		keys = append(keys, key)
	}
	recordManageAudit(c, "redemption.create", map[string]interface{}{
		"name":     redemption.Name,
		"count":    redemption.Count,
		"quota":    logger.LogQuota(redemption.Quota),
		"type":     redemption.Type,
		"max_uses": redemption.MaxUses,
	})
	// 回带落库行：管理端据此就地插入列表，不必等一次全量刷新才看到新码。
	created, err := model.GetRedemptionsByKeys(keys)
	if err != nil {
		common.SysError("failed to load created redemptions: " + err.Error())
		created = nil
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    keys,
		"items":   created,
	})
	return
}

func DeleteRedemption(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	err := model.DeleteRedemptionById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func UpdateRedemption(c *gin.Context) {
	statusOnly := c.Query("status_only")
	redemption := model.Redemption{}
	err := c.ShouldBindJSON(&redemption)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cleanRedemption, err := model.GetRedemptionById(redemption.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if statusOnly == "" {
		if cleanRedemption.Type == common.RedemptionCodeTypeInvite {
			// 注册邀请码是纯门禁、不携带额度：既不该走充值码的额度校验，也不该被
			// 前端传来的 quota 改写成非零（编辑时只允许改名称/有效期）。
			cleanRedemption.Quota = 0
		} else {
			if redemption.Quota <= 0 {
				common.ApiError(c, errors.New("redemption quota must be positive"))
				return
			}
			if err := common.ValidateWalletQuota(redemption.Quota); err != nil {
				common.ApiError(c, err)
				return
			}
			cleanRedemption.Quota = redemption.Quota
		}
		if valid, msg := validateExpiredTime(c, redemption.ExpiredTime); !valid {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
			return
		}
		if redemption.AssignedUserId > 0 && cleanRedemption.MaxUses > 1 {
			// 多份的码改成专属会让"一人一份"失效，换个新码更清楚。
			common.ApiError(c, errors.New("a code limited to one user cannot have multiple uses"))
			return
		}
		if utf8.RuneCountInString(redemption.Remark) > 200 {
			common.ApiError(c, errors.New("redemption remark must be at most 200 characters"))
			return
		}
		// If you add more fields, please also update redemption.Update()
		cleanRedemption.Name = redemption.Name
		cleanRedemption.ExpiredTime = redemption.ExpiredTime
		cleanRedemption.AssignedUserId = redemption.AssignedUserId
		cleanRedemption.Listed = redemption.Listed && cleanRedemption.Type == common.RedemptionCodeTypeTopup
		cleanRedemption.Remark = redemption.Remark
		// 诱捕标记：仅注册邀请码可切换（充值码强制关闭）。
		cleanRedemption.IsTrap = cleanRedemption.Type == common.RedemptionCodeTypeInvite && redemption.IsTrap
	}
	if statusOnly != "" {
		cleanRedemption.Status = redemption.Status
	}
	err = cleanRedemption.Update()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    cleanRedemption,
	})
	return
}

// GetClaimableRedemptions 用户端「可领取」列表：点名给他的专属码 + 已上架陈列的公开码。
// 只下发展示字段，key 不出现在响应里；领取按 id 走。
func GetClaimableRedemptions(c *gin.Context) {
	items, err := model.ClaimableRedemptions(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

// IssueRedemptionChallenge 领取前的一次性人机校验挑战（用途 redeem，绑当前用户）。
// 校验关闭（难度 0）时返回 enabled=false，前端跳过求解。
func IssueRedemptionChallenge(c *gin.Context) {
	id := c.GetInt("id")
	if id == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	writePoWChallenge(c, model.PoWPurposeRedeem, id)
}

// 领取兑换码时人机校验未通过的机器码：前端据此重新取挑战再重试。
const (
	CodeRedemptionVerificationRequired = "REDEMPTION_VERIFICATION_REQUIRED"
	CodeRedemptionVerificationFailed   = "REDEMPTION_VERIFICATION_FAILED"
)

// ClaimRedemption 领取一个专属码或已上架陈列的公开码。核销全部交给
// model.RedeemById —— 与手工输码共用行锁、槽位 CAS 与每用户唯一约束，
// 因此两条入口不会各发一次。
func ClaimRedemption(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	var req struct {
		ChallengeId string `json:"challenge_id"`
		Nonce       string `json:"nonce"`
	}
	_ = c.ShouldBindJSON(&req)
	userId := c.GetInt("id")
	if code := consumeRedeemChallenge(userId, req.ChallengeId, req.Nonce); code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": code, "code": code})
		return
	}
	quota, err := model.RedeemById(id, userId)
	if err != nil {
		redemptionErrorResponse(c, err)
		return
	}
	notifyRedemptionClaimed(userId, id, quota)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": quota})
}

// consumeRedeemChallenge 校验并消费挑战；返回空串表示放行。校验关闭时直接放行。
func consumeRedeemChallenge(userId int, challengeId, nonce string) string {
	if common.ActivationPoWBitsEffective() <= 0 {
		return ""
	}
	switch err := model.ConsumePoWChallenge(challengeId, model.PoWPurposeRedeem, userId, nonce); {
	case errors.Is(err, model.ErrPoWInvalidNonce):
		return CodeRedemptionVerificationFailed
	case err != nil:
		return CodeRedemptionVerificationRequired
	}
	return ""
}

// redemptionErrorResponse 把核销错误翻成用户可读的提示（口径与手工输码一致）。
func redemptionErrorResponse(c *gin.Context, err error) {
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
}

func DeleteInvalidRedemption(c *gin.Context) {
	rows, err := model.DeleteInvalidRedemptions()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    rows,
	})
	return
}

func validateExpiredTime(c *gin.Context, expired int64) (bool, string) {
	if expired != 0 && expired < common.GetTimestamp() {
		return false, i18n.T(c, i18n.MsgRedemptionExpireTimeInvalid)
	}
	return true, ""
}

func DeleteRedemptionBatch(c *gin.Context) {
	var request struct {
		Ids []int `json:"ids" binding:"required,min=1,max=1000,dive,gt=0"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	count, err := model.BatchDeleteRedemptions(request.Ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "redemption.delete_batch", map[string]any{
		"count":                    count,
		"total":                    len(request.Ids),
		"requested_redemption_ids": request.Ids,
	})
	common.ApiSuccess(c, count)
}
