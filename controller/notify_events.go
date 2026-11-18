// @muw-owned
package controller

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// notifyTopUpCredited 充值到账通知（epay 回调 / 管理员补单共用），按订单号幂等。
func notifyTopUpCredited(tradeNo string) {
	topUp := model.GetTopUpByTradeNo(tradeNo)
	if topUp == nil || topUp.UserId <= 0 || topUp.Amount <= 0 {
		return
	}
	credited, err := common.WalletQuotaFromDecimalStrict(
		decimal.NewFromInt(topUp.Amount).Mul(decimal.NewFromFloat(common.QuotaPerUnit)))
	if err != nil || credited <= 0 {
		return
	}
	user, err := model.GetUserById(topUp.UserId, false)
	if err != nil {
		return
	}
	amount := logger.FormatUserQuota(credited)
	balance := logger.FormatUserQuota(user.Quota)
	content := fmt.Sprintf("订单 %s 的充值已到账，本次增加 %s。\n当前余额：%s。", tradeNo, amount, balance)
	_ = service.NotifyUserEvent(user.Id, dto.NotifyTypeTopUpSuccess, "充值已到账", content,
		map[string]string{"amount": amount, "balance": balance, "trade_no": tradeNo},
		"topup-success:"+tradeNo)
}

// notifyRedemptionClaimed 领取兑换码成功通知，同一码对同一用户只发一次。
func notifyRedemptionClaimed(userId, redemptionId, quota int) {
	name := fmt.Sprintf("#%d", redemptionId)
	if code, err := model.GetRedemptionById(redemptionId); err == nil && code != nil && code.Name != "" {
		name = code.Name
	}
	balance := ""
	if user, err := model.GetUserById(userId, false); err == nil {
		balance = logger.FormatUserQuota(user.Quota)
	}
	amount := logger.FormatUserQuota(quota)
	content := fmt.Sprintf("兑换码「%s」已领取成功，本次到账 %s。\n当前余额：%s。", name, amount, balance)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeRedemptionClaim, "兑换码已领取："+name, content,
		map[string]string{"name": name, "quota": amount, "balance": balance},
		fmt.Sprintf("redemption-claim:%d:%d", redemptionId, userId))
}

// notifyQuotaAdjusted 管理员手动调整额度后的通知（金额变化对用户是强感知事件）。
func notifyQuotaAdjusted(adjustment *model.UserQuotaAdjustment) {
	if adjustment == nil {
		return
	}
	before := logger.FormatUserQuota(adjustment.Before)
	after := logger.FormatUserQuota(adjustment.After)
	delta := adjustment.After - adjustment.Before
	deltaText := "+" + logger.FormatUserQuota(delta)
	if delta < 0 {
		deltaText = "-" + logger.FormatUserQuota(-delta)
	}
	content := fmt.Sprintf("钱包额度已由 %s 调整为 %s（%s）。\n如非本人预期，请联系站点管理员。", before, after, deltaText)
	_ = service.NotifyUserEvent(adjustment.UserID, dto.NotifyTypeQuotaAdjusted, "你的钱包额度已被调整", content,
		map[string]string{"before": before, "after": after, "delta": deltaText}, "")
}

// notifySpacePurchased 云空间购买成功通知。
func notifySpacePurchased(userId, cost int, mb int64) {
	balance := ""
	if user, err := model.GetUserById(userId, false); err == nil {
		balance = logger.FormatUserQuota(user.Quota)
	}
	amount := logger.FormatUserQuota(cost)
	capacity := fmt.Sprintf("%d MB", mb)
	content := fmt.Sprintf("已购买云空间 %s，本次扣除 %s。\n当前余额：%s。", capacity, amount, balance)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSpacePurchase, "云空间已扩容", content,
		map[string]string{"capacity": capacity, "amount": amount, "balance": balance}, "")
}

// notifyTimeText 是通知里统一使用的时间格式（服务器本地时区）。
func notifyTimeText() string { return time.Now().Format("2006-01-02 15:04") }

// notifySecurityLocalized 沿用安全邮件的本地化文案投递一条安全通知；
// 站点模板仍可在「通知」页覆盖，用户通道设置照常生效。
func notifySecurityLocalized(c *gin.Context, userId int, notifyType, eventText string, vars map[string]string) bool {
	lang := service.AccountMailLanguage(c, userId)
	title := i18n.Translate(lang, i18n.MsgEmailSecurityNoticeSubject, map[string]any{"SystemName": common.SystemName})
	content := fmt.Sprintf("%s\n%s",
		i18n.Translate(lang, i18n.MsgEmailSecurityNoticeChanged, map[string]any{"Event": eventText}),
		i18n.Translate(lang, i18n.MsgEmailSecurityNoticeAdvice))
	merged := map[string]string{"event": eventText}
	for key, value := range vars {
		merged[key] = value
	}
	return service.NotifyUserEvent(userId, notifyType, title, content, merged, "") == nil
}

// notifyPasswordChanged 密码修改（本人修改或管理员重置）。
func notifyPasswordChanged(c *gin.Context, userId int, source string) bool {
	lang := service.AccountMailLanguage(c, userId)
	event := i18n.Translate(lang, i18n.MsgSecurityEventPasswordUpdated)
	return notifySecurityLocalized(c, userId, dto.NotifyTypeSecurityPassword, event, map[string]string{
		"source": source,
		"time":   notifyTimeText(),
		"ip":     c.ClientIP(),
	})
}

// notifyOAuthChange 第三方登录绑定 / 解绑。
func notifyOAuthChange(c *gin.Context, userId int, action, provider string) bool {
	lang := service.AccountMailLanguage(c, userId)
	var event string
	if action == "绑定" {
		event = i18n.Translate(lang, i18n.MsgSecurityEventLoginLinked, map[string]any{"Provider": provider})
	} else {
		event = i18n.Translate(lang, i18n.MsgSecurityEventLoginUnlinked)
	}
	return notifySecurityLocalized(c, userId, dto.NotifyTypeSecurityOAuth, event, map[string]string{
		"action":   action,
		"provider": provider,
		"time":     notifyTimeText(),
	})
}

// notifyTwoFAChanged 两步验证变更。
func notifyTwoFAChanged(c *gin.Context, userId int, action string) {
	now := notifyTimeText()
	content := fmt.Sprintf("你的账号于 %s %s两步验证。\n如果不是你本人操作，请立即联系站点管理员。", now, action)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSecurityTwoFA, "两步验证已"+action, content,
		map[string]string{"action": action, "time": now, "ip": c.ClientIP()}, "")
}

// notifyPasskeyChanged 通行密钥变更。
func notifyPasskeyChanged(c *gin.Context, userId int, action string) {
	now := notifyTimeText()
	content := fmt.Sprintf("你的账号于 %s %s通行密钥。\n如果不是你本人操作，请立即联系站点管理员。", now, action)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSecurityPasskey, "通行密钥已"+action, content,
		map[string]string{"action": action, "time": now, "ip": c.ClientIP()}, "")
}

// notifySessionsRevoked 其他设备会话被退出。
func notifySessionsRevoked(c *gin.Context, userId int, count int64) {
	if count <= 0 {
		return
	}
	now := notifyTimeText()
	content := fmt.Sprintf("你的账号于 %s 退出了 %d 个其他设备的登录。\n如果不是你本人操作，请立即修改密码。", now, count)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSecuritySession, "其他设备已退出登录", content,
		map[string]string{"count": fmt.Sprintf("%d", count), "time": now}, "")
}

// notifyUserStatusChanged 账号被管理员停用 / 启用。
func notifyUserStatusChanged(c *gin.Context, userId int, status string) {
	now := notifyTimeText()
	content := fmt.Sprintf("你的账号已于 %s 变更为「%s」。\n原因：管理员操作。\n如有疑问，请联系站点管理员。", now, status)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeUserStatus, "账号状态变更："+status, content,
		map[string]string{"status": status, "reason": "管理员操作", "time": now}, "")
}

// notifyTokenChanged API 密钥 / 访问令牌增删通知。
func notifyTokenChanged(userId int, action, name string) {
	now := notifyTimeText()
	content := fmt.Sprintf("你的账号在 %s %s了 API 密钥「%s」。\n如果不是你本人操作，请立即删除该密钥并修改密码。", now, action, name)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSecurityToken, "API 密钥已"+action+"："+name, content,
		map[string]string{"action": action, "name": name, "time": now}, "")
}

// notifyInviteActivated 邀请码激活结果。
func notifyInviteActivated(userId int, result string) {
	now := notifyTimeText()
	content := fmt.Sprintf("你的邀请码激活于 %s 完成：%s。\n如有疑问，请联系站点管理员。", now, result)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeInviteActivated, "邀请码激活结果", content,
		map[string]string{"time": now, "result": result}, "")
}

// notifyGroupChanged 用户组变化。
func notifyGroupChanged(c *gin.Context, userId int, before, after string) {
	if before == after {
		return
	}
	now := notifyTimeText()
	content := fmt.Sprintf("你的用户组已于 %s 由 %s 变更为 %s，可用模型与价格可能随之变化。", now, before, after)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeGroupChange, "用户组已变更："+after, content,
		map[string]string{"group_before": before, "group_after": after, "time": now}, "")
}

// notifyApiDomainChanged 专属 API 地址变更（前缀或母域导致主地址变化时）。
func notifyApiDomainChanged(c *gin.Context, userId int, oldLabel, newLabel string) {
	if oldLabel == newLabel || newLabel == "" {
		return
	}
	domains := common.ApiDomains
	if len(domains) == 0 && common.ApiDomain != "" {
		domains = []string{common.ApiDomain}
	}
	if len(domains) == 0 {
		return
	}
	domain := domains[0]
	oldAddress := ""
	if oldLabel != "" {
		oldAddress = oldLabel + "." + domain
	}
	newAddress := newLabel + "." + domain
	now := notifyTimeText()
	content := fmt.Sprintf("你的专属 API 地址已于 %s 变更：\n原地址：%s\n新地址：%s\n请及时更新客户端配置；旧地址可能已停止服务。", now, oldAddress, newAddress)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeApiDomainChange, "专属 API 地址已变更", content,
		map[string]string{"old_address": oldAddress, "new_address": newAddress, "time": now}, "")
}

// sameStringSlice 比较两个字符串切片（顺序敏感），用于判断配置是否真的变了。
func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
