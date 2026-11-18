// @muw-owned
package notification_setting

import "github.com/QuantumNous/new-api/relaykit/dto"

// 用户侧事件通知（）：钱包、安全、订阅与站点变更。
//
// 目录里标了 DefaultDisabled 的类型，在管理员没单独配过「这类通知发往」时整类停发
// （等价于一个通道都不勾，站内也不留档）；管理员打开后按常规路由投递。
var userAllChannels = []string{"站内消息", "邮件", "Webhook", "Bark", "Gotify"}

var userEventDescriptors = []Descriptor{
	{
		Type:       dto.NotifyTypeTopUpSuccess,
		Audience:   AudienceUser,
		Title:      "充值到账",
		Trigger:    "易支付回调或管理员补单把一笔充值订单标记为成功、额度已入账时发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每笔订单一条；回调重放不会重复发送",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "amount", Label: "本次到账额度", Sample: "1,000,000"},
			{Name: "balance", Label: "当前余额", Sample: "2,500,000"},
			{Name: "trade_no", Label: "订单号", Sample: "EPAY20261119001"},
		},
		Sample:         map[string]string{"amount": "1,000,000", "balance": "2,500,000", "trade_no": "EPAY20261119001"},
		DefaultSubject: func(string) string { return "充值已到账" },
		DefaultBody: func(string) string {
			return "订单 {{trade_no}} 的充值已到账，本次增加 {{amount}}。\n当前余额：{{balance}}。"
		},
	},
	{
		Type:            dto.NotifyTypeRedemptionClaim,
		Audience:        AudienceUser,
		Title:           "兑换码领取",
		Trigger:         "用户在钱包的兑换码弹窗领取专属码或已上架公开码成功时发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次领取一条；同一兑换码只发一次",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "name", Label: "兑换码名称", Sample: "新人礼包"},
			{Name: "quota", Label: "本次到账额度", Sample: "500,000"},
			{Name: "balance", Label: "当前余额", Sample: "2,500,000"},
		},
		Sample:         map[string]string{"name": "新人礼包", "quota": "500,000", "balance": "2,500,000"},
		DefaultSubject: func(string) string { return "兑换码已领取：{{name}}" },
		DefaultBody: func(string) string {
			return "兑换码「{{name}}」已领取成功，本次到账 {{quota}}。\n当前余额：{{balance}}。"
		},
	},
	{
		Type:            dto.NotifyTypeQuotaAdjusted,
		Audience:        AudienceUser,
		Title:           "额度调整",
		Trigger:         "管理员手动增加、扣减或覆盖某个账号的钱包额度后发送（批量修数据时可在通知设置里关掉这类）。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次调整一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "before", Label: "调整前额度", Sample: "1,000,000"},
			{Name: "after", Label: "调整后额度", Sample: "1,500,000"},
			{Name: "delta", Label: "变化量", Sample: "+500,000"},
		},
		Sample:         map[string]string{"before": "1,000,000", "after": "1,500,000", "delta": "+500,000"},
		DefaultSubject: func(string) string { return "你的钱包额度已被调整" },
		DefaultBody: func(string) string {
			return "钱包额度已由 {{before}} 调整为 {{after}}（{{delta}}）。\n如非本人预期，请联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeSpacePurchase,
		Audience:   AudienceUser,
		Title:      "云空间购买",
		Trigger:    "用户用余额购买云空间容量、扩容成功时发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次购买一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "capacity", Label: "本次扩容", Sample: "5 GB"},
			{Name: "amount", Label: "扣除额度", Sample: "500,000"},
			{Name: "balance", Label: "当前余额", Sample: "2,000,000"},
		},
		Sample:         map[string]string{"capacity": "5 GB", "amount": "500,000", "balance": "2,000,000"},
		DefaultSubject: func(string) string { return "云空间已扩容" },
		DefaultBody: func(string) string {
			return "已购买云空间 {{capacity}}，本次扣除 {{amount}}。\n当前余额：{{balance}}。"
		},
	},
	{
		Type:            dto.NotifyTypePaymentFailed,
		Audience:        AudienceUser,
		Title:           "支付未完成",
		Trigger:         "充值订单被标记为失败或过期时发送；成功到账另发「充值到账」。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每笔订单一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "trade_no", Label: "订单号", Sample: "EPAY20261119002"},
			{Name: "amount", Label: "订单金额", Sample: "10.00"},
			{Name: "status", Label: "订单状态", Sample: "已过期"},
		},
		Sample:         map[string]string{"trade_no": "EPAY20261119002", "amount": "10.00", "status": "已过期"},
		DefaultSubject: func(string) string { return "充值订单未完成：{{trade_no}}" },
		DefaultBody: func(string) string {
			return "订单 {{trade_no}}（{{amount}}）状态为{{status}}，额度未到账。\n可以重新发起支付；如已扣款未到账，请联系管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeSubscriptionExpiring,
		Audience:   AudienceUser,
		Title:      "订阅即将到期",
		Trigger:    "订阅在 3 天或 1 天内到期且未开启自动续费时提醒一次。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每个订阅每个到期周期最多 2 条（3 天、1 天各一条）",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "plan", Label: "套餐名称", Sample: "标准版月付"},
			{Name: "end_time", Label: "到期时间", Sample: "2026-11-22 18:00"},
			{Name: "days", Label: "剩余天数", Sample: "3"},
		},
		Sample:         map[string]string{"plan": "标准版月付", "end_time": "2026-11-22 18:00", "days": "3"},
		DefaultSubject: func(string) string { return "订阅即将到期：{{plan}}" },
		DefaultBody: func(string) string {
			return "订阅「{{plan}}」将在 {{end_time}} 到期（剩 {{days}} 天）。\n如需继续使用，请提前续费。"
		},
	},
	{
		Type:            dto.NotifyTypeSubscriptionAutoRenewFailed,
		Audience:        AudienceUser,
		Title:           "自动续费失败",
		Trigger:         "到期自动续费扣款失败时发送（余额不足、套餐已下架等）。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每个订阅每个到期周期一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "plan", Label: "套餐名称", Sample: "标准版月付"},
			{Name: "reason", Label: "失败原因", Sample: "余额不足"},
		},
		Sample:         map[string]string{"plan": "标准版月付", "reason": "余额不足"},
		DefaultSubject: func(string) string { return "自动续费失败：{{plan}}" },
		DefaultBody: func(string) string {
			return "订阅「{{plan}}」的自动续费没有成功（{{reason}}），到期后将不再自动续期。\n补足余额后可以手动续费。"
		},
	},
	{
		Type:            dto.NotifyTypeSubscriptionEnded,
		Audience:        AudienceUser,
		Title:           "订阅到期",
		Trigger:         "订阅到期、取消或作废后，用户组回落到默认组时发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每个订阅一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "plan", Label: "套餐名称", Sample: "标准版月付"},
			{Name: "end_time", Label: "到期时间", Sample: "2026-11-22 18:00"},
			{Name: "group_before", Label: "原用户组", Sample: "tier2"},
			{Name: "group_after", Label: "当前用户组", Sample: "default"},
		},
		Sample: map[string]string{"plan": "标准版月付", "end_time": "2026-11-22 18:00", "group_before": "tier2", "group_after": "default"},
		DefaultSubject: func(string) string {
			return "订阅已到期：{{plan}}"
		},
		DefaultBody: func(string) string {
			return "订阅「{{plan}}」已于 {{end_time}} 到期。\n用户组由 {{group_before}} 回落为 {{group_after}}，可用模型可能随之变化。"
		},
	},
	{
		Type:       dto.NotifyTypeSubscriptionChanged,
		Audience:   AudienceUser,
		Title:      "订阅变更",
		Trigger:    "订阅购买、续费、升降配成功后发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每笔订阅订单一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "plan", Label: "套餐名称", Sample: "标准版月付"},
			{Name: "action", Label: "操作", Sample: "购买"},
			{Name: "end_time", Label: "新的到期时间", Sample: "2026-12-22 18:00"},
		},
		Sample:         map[string]string{"plan": "标准版月付", "action": "购买", "end_time": "2026-12-22 18:00"},
		DefaultSubject: func(string) string { return "订阅已{{action}}：{{plan}}" },
		DefaultBody: func(string) string {
			return "订阅「{{plan}}」已完成{{action}}，当前有效期至 {{end_time}}。"
		},
	},
	{
		Type:       dto.NotifyTypeSecurityPassword,
		Audience:   AudienceUser,
		Title:      "密码变更",
		Trigger:    "用户自己修改密码，或管理员重置密码后发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次变更一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "time", Label: "变更时间", Sample: "2026-11-19 01:20"},
			{Name: "ip", Label: "来源 IP", Sample: "203.0.113.7"},
			{Name: "source", Label: "变更来源", Sample: "本人修改"},
		},
		Sample:         map[string]string{"time": "2026-11-19 01:20", "ip": "203.0.113.7", "source": "本人修改"},
		DefaultSubject: func(string) string { return "账号密码已修改" },
		DefaultBody: func(string) string {
			return "你的账号密码已于 {{time}} 修改（{{source}}，来源 IP {{ip}}）。\n如果不是你本人操作，请立即联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeSecurityTwoFA,
		Audience:   AudienceUser,
		Title:      "两步验证变更",
		Trigger:    "开启、关闭两步验证或重新生成备用码后发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次变更一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "action", Label: "操作", Sample: "开启"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
			{Name: "ip", Label: "来源 IP", Sample: "203.0.113.7"},
		},
		Sample:         map[string]string{"action": "开启", "time": "2026-11-19 01:20", "ip": "203.0.113.7"},
		DefaultSubject: func(string) string { return "两步验证已{{action}}" },
		DefaultBody: func(string) string {
			return "你的账号已{{action}}两步验证（{{time}}，来源 IP {{ip}}）。\n如果不是你本人操作，请立即联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeSecurityPasskey,
		Audience:   AudienceUser,
		Title:      "通行密钥变更",
		Trigger:    "新增、删除通行密钥，或管理员重置通行密钥后发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次变更一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "action", Label: "操作", Sample: "新增"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
			{Name: "ip", Label: "来源 IP", Sample: "203.0.113.7"},
		},
		Sample:         map[string]string{"action": "新增", "time": "2026-11-19 01:20", "ip": "203.0.113.7"},
		DefaultSubject: func(string) string { return "通行密钥已{{action}}" },
		DefaultBody: func(string) string {
			return "你的账号已{{action}}通行密钥（{{time}}，来源 IP {{ip}}）。\n如果不是你本人操作，请立即联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeSecurityOAuth,
		Audience:   AudienceUser,
		Title:      "第三方登录绑定变更",
		Trigger:    "绑定或解绑第三方登录（OAuth）后发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次变更一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "action", Label: "操作", Sample: "绑定"},
			{Name: "provider", Label: "第三方平台", Sample: "LinuxDO"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"action": "绑定", "provider": "LinuxDO", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "第三方登录已{{action}}：{{provider}}" },
		DefaultBody: func(string) string {
			return "你的账号已{{action}} {{provider}} 登录（{{time}}）。\n如果不是你本人操作，请立即联系站点管理员。"
		},
	},
	{
		Type:            dto.NotifyTypeSecuritySession,
		Audience:        AudienceUser,
		Title:           "其他设备下线",
		Trigger:         "用户主动「退出其他设备」，或登录态被服务端回收时发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次操作一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "count", Label: "下线会话数", Sample: "3"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"count": "3", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "其他设备已退出登录" },
		DefaultBody: func(string) string {
			return "你的账号在 {{time}} 退出了 {{count}} 个其他设备的登录。\n如果不是你本人操作，请立即修改密码。"
		},
	},
	{
		Type:       dto.NotifyTypeSecurityLogin,
		Audience:   AudienceUser,
		Title:      "新设备登录",
		Trigger:    "从一个此前没见过的 IP + 浏览器组合登录网页时发送；同一组合 30 天内只提醒一次。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "同一 IP + UA 30 天内一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "time", Label: "登录时间", Sample: "2026-11-19 01:20"},
			{Name: "ip", Label: "登录 IP", Sample: "203.0.113.7"},
			{Name: "device", Label: "浏览器 / 客户端", Sample: "Chrome on Windows"},
		},
		Sample:         map[string]string{"time": "2026-11-19 01:20", "ip": "203.0.113.7", "device": "Chrome on Windows"},
		DefaultSubject: func(string) string { return "新设备登录提醒" },
		DefaultBody: func(string) string {
			return "你的账号于 {{time}} 在新设备登录：{{device}}，IP {{ip}}。\n如果是你本人，可以忽略这封通知；否则请立即修改密码。"
		},
	},
	{
		Type:            dto.NotifyTypeSecurityToken,
		Audience:        AudienceUser,
		Title:           "API 密钥变更",
		Trigger:         "创建、删除 API 密钥或访问令牌后发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次变更一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "action", Label: "操作", Sample: "创建"},
			{Name: "name", Label: "密钥名称", Sample: "laptop"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"action": "创建", "name": "laptop", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "API 密钥已{{action}}：{{name}}" },
		DefaultBody: func(string) string {
			return "你的账号在 {{time}} {{action}}了 API 密钥「{{name}}」。\n如果不是你本人操作，请立即删除该密钥并修改密码。"
		},
	},
	{
		Type:       dto.NotifyTypeUserStatus,
		Audience:   AudienceUser,
		Title:      "账号状态变更",
		Trigger:    "账号被管理员停用或重新启用时发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次状态变化一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "status", Label: "新状态", Sample: "已停用"},
			{Name: "reason", Label: "原因", Sample: "违规使用"},
			{Name: "time", Label: "操作时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"status": "已停用", "reason": "违规使用", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "账号状态变更：{{status}}" },
		DefaultBody: func(string) string {
			return "你的账号已于 {{time}} 变更为「{{status}}」。\n原因：{{reason}}。\n如有疑问，请联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeApiDomainChange,
		Audience:   AudienceUser,
		Title:      "专属 API 地址变更",
		Trigger:    "管理员修改账号的专属域前缀，或站点调整专属 API 母域后，受影响用户收到一次。",
		Recipients: "受影响用户",
		Channels:   userAllChannels,
		RateLimit:  "每次变更一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "old_address", Label: "原地址", Sample: "old.api.example.com"},
			{Name: "new_address", Label: "新地址", Sample: "new.api.example.com"},
			{Name: "time", Label: "生效时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"old_address": "old.api.example.com", "new_address": "new.api.example.com", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "专属 API 地址已变更" },
		DefaultBody: func(string) string {
			return "你的专属 API 地址已于 {{time}} 变更：\n原地址：{{old_address}}\n新地址：{{new_address}}\n请及时更新客户端配置；旧地址可能已停止服务。"
		},
	},
	{
		Type:       dto.NotifyTypeAnnouncement,
		Audience:   AudienceUser,
		Title:      "新公告",
		Trigger:    "管理员保存公告列表且新增条目已到发布时间时，向所有启用用户群发一次。",
		Recipients: "所有启用中的用户",
		Channels:   userAllChannels,
		// 公告默认只进站内：群发面太大，需要发信时由管理员显式勾上。
		DefaultChannels: []string{dto.NotifyTypeWeb},
		RateLimit:       "每条公告一次；同一公告不重复发送",
		Editable:        true,
		Vars: []VarInfo{
			{Name: "title", Label: "公告标题", Sample: "模型价格调整"},
			{Name: "content", Label: "公告内容", Sample: "自 12 月 1 日起……"},
			{Name: "date", Label: "发布日期", Sample: "2026-11-19"},
		},
		Sample:         map[string]string{"title": "模型价格调整", "content": "自 12 月 1 日起……", "date": "2026-11-19"},
		DefaultSubject: func(string) string { return "站点公告：{{title}}" },
		DefaultBody: func(string) string {
			return "{{title}}（{{date}}）\n\n{{content}}"
		},
	},
	{
		Type:            dto.NotifyTypeInviteActivated,
		Audience:        AudienceUser,
		Title:           "邀请码激活",
		Trigger:         "使用邀请码激活账号成功，或受邀账号因钓鱼邀请码被停用时发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次激活一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "time", Label: "激活时间", Sample: "2026-11-19 01:20"},
			{Name: "result", Label: "结果", Sample: "激活成功"},
		},
		Sample:         map[string]string{"time": "2026-11-19 01:20", "result": "激活成功"},
		DefaultSubject: func(string) string { return "邀请码激活结果" },
		DefaultBody: func(string) string {
			return "你的邀请码激活于 {{time}} 完成：{{result}}。\n如有疑问，请联系站点管理员。"
		},
	},
	{
		Type:       dto.NotifyTypeCreditChange,
		Audience:   AudienceUser,
		Title:      "信用分变更",
		Trigger:    "信用分被扣减或因违规被冻结时发送。",
		Recipients: "用户本人",
		Channels:   userAllChannels,
		RateLimit:  "每次扣分记录一条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "delta", Label: "本次变化", Sample: "-5"},
			{Name: "score", Label: "当前信用分", Sample: "85"},
			{Name: "reason", Label: "原因", Sample: "关键词命中"},
		},
		Sample:         map[string]string{"delta": "-5", "score": "85", "reason": "关键词命中"},
		DefaultSubject: func(string) string { return "信用分已变更" },
		DefaultBody: func(string) string {
			return "你的信用分变化 {{delta}}，当前为 {{score}}。\n原因：{{reason}}。"
		},
	},
	{
		Type:            dto.NotifyTypeGroupChange,
		Audience:        AudienceUser,
		Title:           "用户组变更",
		Trigger:         "管理员直接调整用户组，或固定分组生效 / 失效导致用户组变化时发送。",
		Recipients:      "用户本人",
		Channels:        userAllChannels,
		RateLimit:       "每次变化一条",
		Editable:        true,
		DefaultDisabled: true,
		Vars: []VarInfo{
			{Name: "group_before", Label: "原用户组", Sample: "default"},
			{Name: "group_after", Label: "当前用户组", Sample: "tier2"},
			{Name: "time", Label: "变更时间", Sample: "2026-11-19 01:20"},
		},
		Sample:         map[string]string{"group_before": "default", "group_after": "tier2", "time": "2026-11-19 01:20"},
		DefaultSubject: func(string) string { return "用户组已变更：{{group_after}}" },
		DefaultBody: func(string) string {
			return "你的用户组已于 {{time}} 由 {{group_before}} 变更为 {{group_after}}，可用模型与价格可能随之变化。"
		},
	},
}

func init() {
	descriptors = append(descriptors, userEventDescriptors...)
}
