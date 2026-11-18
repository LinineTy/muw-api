// @muw-owned
package dto

type Notify struct {
	Type    string `json:"type"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Values  []any  `json:"values"`
	// Vars 命名占位符（）：模板覆盖用 {{name}} 取，比位置参数稳定。
	// 只有同时提供 Values 与 Vars 的调用点才有结构化变量，其余类型模板里只能用 {{value}}。
	Vars map[string]string `json:"vars,omitempty"`
}

const ContentValueParam = "{{value}}"

const (
	NotifyTypeQuotaExceed   = "quota_exceed"
	NotifyTypeChannelUpdate = "channel_update"
	NotifyTypeChannelTest   = "channel_test"
	// NotifyTypeAccountProbe 账户恢复探测连续失败（管理员收）
	NotifyTypeAccountProbe = "account_probe"
	// NotifyTypeAccountStatus 账户被自动控制停用/启用（管理员收）
	NotifyTypeAccountStatus = "account_status"
	// NotifyTypeModelChange 用户可用模型变化（，普通用户收）
	NotifyTypeModelChange = "model_change"
	// NotifyTypeHealthDigest 每日模型健康摘要（，管理员收）
	NotifyTypeHealthDigest = "health_digest"

	// 用户侧事件通知（）：钱包、安全、订阅与站点变更。
	NotifyTypeTopUpSuccess                = "topup_success"
	NotifyTypeRedemptionClaim             = "redemption_claim"
	NotifyTypeQuotaAdjusted               = "quota_adjusted"
	NotifyTypeSpacePurchase               = "space_purchase"
	NotifyTypePaymentFailed               = "payment_failed"
	NotifyTypeSubscriptionExpiring        = "subscription_expiring"
	NotifyTypeSubscriptionAutoRenewFailed = "subscription_auto_renew_failed"
	NotifyTypeSubscriptionEnded           = "subscription_ended"
	NotifyTypeSubscriptionChanged         = "subscription_changed"
	NotifyTypeSecurityPassword            = "security_password"
	NotifyTypeSecurityTwoFA               = "security_2fa"
	NotifyTypeSecurityPasskey             = "security_passkey"
	NotifyTypeSecurityOAuth               = "security_oauth"
	NotifyTypeSecuritySession             = "security_session"
	NotifyTypeSecurityLogin               = "security_login"
	NotifyTypeSecurityToken               = "security_token"
	NotifyTypeUserStatus                  = "user_status"
	NotifyTypeApiDomainChange             = "api_domain_change"
	NotifyTypeAnnouncement                = "announcement"
	NotifyTypeInviteActivated             = "invite_activated"
	NotifyTypeCreditChange                = "credit_change"
	NotifyTypeGroupChange                 = "group_change"
)

func NewNotify(t string, title string, content string, values []any) Notify {
	return Notify{
		Type:    t,
		Title:   title,
		Content: content,
		Values:  values,
	}
}

// WithVars 挂上命名占位符，供站点级模板覆盖使用。
func (n Notify) WithVars(vars map[string]string) Notify {
	n.Vars = vars
	return n
}
