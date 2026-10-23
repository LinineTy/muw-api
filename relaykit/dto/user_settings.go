package dto

type UserSetting struct {
	NotifyType                       string   `json:"notify_type,omitempty"`                          // 历史单选字段：保留写入（首个选中项）以兼容旧前端/旧数据
	NotifyTypes                      []string `json:"notify_types,omitempty"`                         // 通知方式（可多选，累加投递）
	QuotaWarningThreshold            float64  `json:"quota_warning_threshold,omitempty"`              // QuotaWarningThreshold 额度预警阈值
	QuotaWarningEnabled              *bool    `json:"quota_warning_enabled,omitempty"`                // 是否接收余额不足提醒，未设置时接收
	WebhookUrl                       string   `json:"webhook_url,omitempty"`                          // WebhookUrl webhook地址
	WebhookSecret                    string   `json:"webhook_secret,omitempty"`                       // WebhookSecret webhook密钥
	NotificationEmail                string   `json:"notification_email,omitempty"`                   // NotificationEmail 通知邮箱地址
	BarkUrl                          string   `json:"bark_url,omitempty"`                             // BarkUrl Bark推送URL
	GotifyUrl                        string   `json:"gotify_url,omitempty"`                           // GotifyUrl Gotify服务器地址
	GotifyToken                      string   `json:"gotify_token,omitempty"`                         // GotifyToken Gotify应用令牌
	GotifyPriority                   int      `json:"gotify_priority"`                                // GotifyPriority Gotify消息优先级
	UpstreamModelUpdateNotifyEnabled bool     `json:"upstream_model_update_notify_enabled,omitempty"` // 是否接收上游模型更新定时检测通知（仅管理员）
	ChannelNotifyEnabled             *bool    `json:"channel_notify_enabled,omitempty"`               // 是否接收渠道通知（仅管理员），未设置时 root 接收、其他管理员不接收
	AcceptUnsetRatioModel            bool     `json:"accept_unset_model_ratio_model,omitempty"`       // AcceptUnsetRatioModel 是否接受未设置价格的模型
	RecordIpLog                      bool     `json:"record_ip_log,omitempty"`                        // 是否记录请求和错误日志IP
	SidebarModules                   string   `json:"sidebar_modules,omitempty"`                      // SidebarModules 左侧边栏模块配置
	BillingPreference                string   `json:"billing_preference,omitempty"`                   // BillingPreference 扣费策略（订阅/钱包）
	Language                         string   `json:"language,omitempty"`                             // Language 用户语言偏好 (zh, en)
}

var (
	NotifyTypeEmail   = "email"   // Email 邮件
	NotifyTypeWebhook = "webhook" // Webhook
	NotifyTypeBark    = "bark"    // Bark 推送
	NotifyTypeGotify  = "gotify"  // Gotify 推送
	NotifyTypeWeb     = "web"     // 站内消息（网页「消息」窗口，）
)

// EffectiveNotifyTypes 返回实际要投递的通道列表（去重、丢掉非法值）：
//   - notify_types 非空 → 用它；
//   - 否则回落到历史单选字段 notify_type（旧客户端 / 老数据）；
//   - 都为空 → email（与本项目历史默认一致）。
func (s UserSetting) EffectiveNotifyTypes() []string {
	seen := make(map[string]bool, len(s.NotifyTypes))
	out := make([]string, 0, len(s.NotifyTypes))
	for _, typ := range s.NotifyTypes {
		if !IsValidNotifyType(typ) || seen[typ] {
			continue
		}
		seen[typ] = true
		out = append(out, typ)
	}
	if len(out) > 0 {
		return out
	}
	if IsValidNotifyType(s.NotifyType) {
		return []string{s.NotifyType}
	}
	// 新用户/老数据都没配：邮件 + 站内（站内零配置、能在网页消息窗口看到）
	return []string{NotifyTypeEmail, NotifyTypeWeb}
}

// IsValidNotifyType 报告 typ 是否为受支持的额度预警/通知方式。
// 白名单的唯一来源：新增方式时只需改这里，避免各入口的手写校验漏加。
func IsValidNotifyType(typ string) bool {
	switch typ {
	case NotifyTypeEmail, NotifyTypeWebhook, NotifyTypeBark, NotifyTypeGotify, NotifyTypeWeb:
		return true
	default:
		return false
	}
}
