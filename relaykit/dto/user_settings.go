package dto

import "strings"

type UserSetting struct {
	NotifyType                       string              `json:"notify_type,omitempty"`                          // 历史单选字段：保留写入（首个选中项）以兼容旧前端/旧数据
	NotifyTypes                      []string            `json:"notify_types,omitempty"`                         // 通知方式（可多选，累加投递）
	NotifyMatrix                     map[string][]string `json:"notify_matrix,omitempty"`                        // 类型 → 该类型走哪些渠道；缺某类型表示沿用 NotifyTypes 的全部渠道
	QuotaWarningThreshold            float64             `json:"quota_warning_threshold,omitempty"`              // QuotaWarningThreshold 额度预警阈值
	QuotaWarningEnabled              *bool               `json:"quota_warning_enabled,omitempty"`                // 是否接收余额不足提醒，未设置时接收
	WebhookUrl                       string              `json:"webhook_url,omitempty"`                          // WebhookUrl webhook地址
	WebhookSecret                    string              `json:"webhook_secret,omitempty"`                       // WebhookSecret webhook密钥
	NotificationEmail                string              `json:"notification_email,omitempty"`                   // NotificationEmail 通知邮箱地址
	BarkUrl                          string              `json:"bark_url,omitempty"`                             // BarkUrl Bark推送URL
	GotifyUrl                        string              `json:"gotify_url,omitempty"`                           // GotifyUrl Gotify服务器地址
	GotifyToken                      string              `json:"gotify_token,omitempty"`                         // GotifyToken Gotify应用令牌
	GotifyPriority                   int                 `json:"gotify_priority"`                                // GotifyPriority Gotify消息优先级
	UpstreamModelUpdateNotifyEnabled bool                `json:"upstream_model_update_notify_enabled,omitempty"` // 是否接收上游模型更新定时检测通知（仅管理员）
	ChannelNotifyEnabled             *bool               `json:"channel_notify_enabled,omitempty"`               // 是否接收渠道通知（仅管理员），未设置时 root 接收、其他管理员不接收
	AcceptUnsetRatioModel            bool                `json:"accept_unset_model_ratio_model,omitempty"`       // AcceptUnsetRatioModel 是否接受未设置价格的模型
	RecordIpLog                      bool                `json:"record_ip_log,omitempty"`                        // 是否记录请求和错误日志IP
	SidebarModules                   string              `json:"sidebar_modules,omitempty"`                      // SidebarModules 左侧边栏模块配置
	BillingPreference                string              `json:"billing_preference,omitempty"`                   // BillingPreference 扣费策略（订阅/钱包）
	Language                         string              `json:"language,omitempty"`                             // Language 用户语言偏好 (zh, en)
}

var (
	NotifyTypeEmail   = "email"   // Email 邮件
	NotifyTypeWebhook = "webhook" // Webhook
	NotifyTypeBark    = "bark"    // Bark 推送
	NotifyTypeGotify  = "gotify"  // Gotify 推送
	NotifyTypeWeb     = "web"     // 站内消息（网页「消息」窗口，）
)

// EffectiveNotifyTypes 返回实际要投递的通道列表（去重、丢掉非法值）。
//
// 站内消息不可关闭：结果里一定带 web。网页消息窗口是唯一零配置、必然可达的通道，
// 站点公告与运维告警都依赖它；用户能关掉的只是站外那几种推送。
//   - notify_types 非空 → 用它；
//   - 否则回落到历史单选字段 notify_type（旧客户端 / 老数据）；
//   - 都为空 → email（与本项目历史默认一致）。
func (s UserSetting) EffectiveNotifyTypes() []string {
	seen := make(map[string]bool, len(s.NotifyTypes)+1)
	out := make([]string, 0, len(s.NotifyTypes)+1)
	for _, typ := range s.NotifyTypes {
		if !IsValidNotifyType(typ) || seen[typ] {
			continue
		}
		seen[typ] = true
		out = append(out, typ)
	}
	if len(out) == 0 {
		fallback := s.NotifyType
		if !IsValidNotifyType(fallback) {
			fallback = NotifyTypeEmail
		}
		seen[fallback] = true
		out = append(out, fallback)
	}
	if !seen[NotifyTypeWeb] {
		out = append(out, NotifyTypeWeb)
	}
	return out
}

// NotifyCategory 把带后缀的内部类型收敛成目录里的类型。
// 渠道通知的频控键是 channel_update_<渠道ID>_<状态>（按渠道分别计数），
// 落库与模板都只认 channel_update。
func NotifyCategory(t string) string {
	if strings.HasPrefix(t, NotifyTypeChannelUpdate+"_") {
		return NotifyTypeChannelUpdate
	}
	return t
}

// EffectiveChannels 返回某个通知类型实际要走哪些渠道（用户侧口径，站点开关另外判）：
// 渠道总闸（EffectiveNotifyTypes）∩ 该类型的矩阵勾选；矩阵里没这个类型就全用。
// 站内消息不可关闭：它的列无论怎么勾都会补回来。
func (s UserSetting) EffectiveChannels(notifyType string) []string {
	base := s.EffectiveNotifyTypes()
	selected, ok := s.NotifyMatrix[NotifyCategory(notifyType)]
	if !ok {
		return base
	}
	allowed := make(map[string]bool, len(selected)+1)
	for _, channel := range selected {
		if IsValidNotifyType(channel) {
			allowed[channel] = true
		}
	}
	out := make([]string, 0, len(base))
	for _, channel := range base {
		if allowed[channel] || channel == NotifyTypeWeb {
			out = append(out, channel)
		}
	}
	return out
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
