// @muw-owned
// Package notification_setting 维护「通知目录」与「站点级模板覆盖」。
//
// 这一层解决两个问题：
//  1. 管理员看不到站点会发哪些通知、发给谁、什么时候发 —— 目录把代码里的触发点
//     变成可读数据（controller → GET /api/notification/catalog）；
//  2. 邮件正文写死在代码里，既看不见也改不了 —— 覆盖值存 options.notify.templates，
//     留空的字段继续用内置文案，所以多语言与升级不受影响。
package notification_setting

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// OptionKey 是站点级模板覆盖的 options 键。
const OptionKey = "notify.templates"

const (
	AudienceUser  = "user"
	AudienceAdmin = "admin"
)

// Override 是一个通知类型的站点级覆盖。
// Disabled=true 表示该类型整站不投递（站内消息也不落库）。
type Override struct {
	Disabled bool   `json:"disabled,omitempty"`
	Subject  string `json:"subject,omitempty"`
	Body     string `json:"body,omitempty"`
}

func (o Override) IsZero() bool {
	return !o.Disabled && strings.TrimSpace(o.Subject) == "" && strings.TrimSpace(o.Body) == ""
}

var (
	mu        sync.RWMutex
	overrides = map[string]Override{}
)

// Category 把带后缀的内部类型收敛成目录里的类型（实现落在 dto，用户侧解析同样要用）。
func Category(t string) string {
	return dto.NotifyCategory(t)
}

// SetOverridesFromJSONString 解析并替换当前覆盖值（供 options 加载与保存复用）。
func SetOverridesFromJSONString(value string) error {
	parsed, err := ParseOverrides(value)
	if err != nil {
		return err
	}
	mu.Lock()
	overrides = parsed
	mu.Unlock()
	return nil
}

// ParseOverrides 只校验不落地，便于保存前先挡住坏配置。
func ParseOverrides(value string) (map[string]Override, error) {
	out := map[string]Override{}
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil, fmt.Errorf("通知模板配置不是合法 JSON：%v", err)
	}
	for typ, ov := range out {
		if _, ok := DescriptorFor(typ); !ok {
			return nil, fmt.Errorf("未知的通知类型“%s”", typ)
		}
		if err := ValidateOverride(typ, ov); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Snapshot 返回覆盖值副本。
func Snapshot() map[string]Override {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string]Override, len(overrides))
	for k, v := range overrides {
		out[k] = v
	}
	return out
}

func GetOverride(typ string) (Override, bool) {
	mu.RLock()
	defer mu.RUnlock()
	ov, ok := overrides[Category(typ)]
	return ov, ok
}

// EncodeOverrides 序列化覆盖值（保存前由 controller 调用）。
func EncodeOverrides(m map[string]Override) (string, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// Apply 按站点覆盖改写一条通知。第二个返回值为 true 表示该类型被整站关闭。
func Apply(n dto.Notify) (dto.Notify, bool) {
	ov, ok := GetOverride(n.Type)
	if !ok {
		return n, false
	}
	if ov.Disabled {
		return n, true
	}
	if s := strings.TrimSpace(ov.Subject); s != "" {
		n.Title = RenderText(s, n)
	}
	if b := strings.TrimSpace(ov.Body); b != "" {
		n.Content = RenderText(b, n)
	}
	return n, false
}

var placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)

// RenderText 渲染模板：{{name}} 取命名变量，{{value}} 保持既有的按序替换语义，
// {{site}} 换成站点名称。
func RenderText(tpl string, n dto.Notify) string {
	out := placeholderPattern.ReplaceAllStringFunc(tpl, func(m string) string {
		sub := placeholderPattern.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		name := sub[1]
		switch {
		case strings.EqualFold(name, "site"):
			return common.SystemName
		case strings.EqualFold(name, "value"):
			return m // 交给下面的按序替换
		}
		if v, ok := n.Vars[name]; ok {
			return v
		}
		if v, ok := n.Vars[strings.ToLower(name)]; ok {
			return v
		}
		return m
	})
	for _, v := range n.Values {
		if !strings.Contains(out, dto.ContentValueParam) {
			break
		}
		out = strings.Replace(out, dto.ContentValueParam, fmt.Sprintf("%v", v), 1)
	}
	return out
}

// ---------------------------------------------------------------------------
// 目录
// ---------------------------------------------------------------------------

// VarInfo 描述一个可用占位符。
type VarInfo struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Sample string `json:"sample"`
}

// Descriptor 是一条通知的说明书。
type Descriptor struct {
	Type       string            `json:"type"`
	Audience   string            `json:"audience"`
	Title      string            `json:"title"`
	Trigger    string            `json:"trigger"`
	Recipients string            `json:"recipients"`
	Channels   []string          `json:"channels"`
	RateLimit  string            `json:"rate_limit"`
	Editable   bool              `json:"editable"`
	Vars       []VarInfo         `json:"vars"`
	Sample     map[string]string `json:"sample"`
	// RequiredVars 正文里必须出现的占位符。系统邮件（验证码/重置链接）改成可编辑
	// 之后，管理员一旦把关键占位符删掉，这封信就没用了——保存在入口挡下来。
	RequiredVars []string `json:"required_vars,omitempty"`

	// Mail 表示这条通知真的会走邮件（出站时会被全局邮件外壳包裹）。
	// 由 Channels 推出，前端据此决定预览要不要套外壳。
	Mail bool `json:"mail"`

	// DefaultDisabled 为 true 的类型在管理员没单独配过通道时默认整类停发
	// （等价于「这类通知发往」一个都不勾）。管理员打开后按常规路由投递。
	DefaultDisabled bool `json:"default_disabled,omitempty"`

	// DefaultChannels 是管理员没配过时这类通知默认使用的通道（键：web/email/...）。
	// nil = 跟随站点通道总闸；非 nil 时只在这些通道里投递。公告用它把默认面收窄到站内，
	// 避免一次群发把全站用户的邮箱都写一遍。
	DefaultChannels []string `json:"default_channels,omitempty"`

	DefaultSubject func(lang string) string `json:"-"`
	DefaultBody    func(lang string) string `json:"-"`
}

func (d Descriptor) varSet() map[string]bool {
	out := map[string]bool{"value": true, "site": true}
	for _, v := range d.Vars {
		out[v.Name] = true
	}
	return out
}

var descriptors = []Descriptor{
	{
		Type:       dto.NotifyTypeQuotaExceed,
		Audience:   AudienceUser,
		Title:      "余额不足提醒",
		Trigger:    "钱包余额或订阅剩余额度在这一次扣费中从「不低于阈值」跨到「低于阈值」。已经在阈值以下的继续消费不会重复提醒，充值回到阈值以上后才会再算一次。",
		Recipients: "用户本人",
		Channels:   []string{"站内消息", "邮件", "Webhook", "Bark", "Gotify"},
		RateLimit:  "每个用户、每个窗口最多 2 条（NOTIFY_LIMIT_COUNT），并且只在跨阈值时触发",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "prompt", Label: "提醒标题（额度用尽 / 订阅额度用尽）", Sample: "额度不足提醒"},
			{Name: "quota", Label: "剩余额度", Sample: "$1.00"},
			{Name: "link", Label: "充值链接", Sample: "https://example.com/wallet"},
		},
		Sample: map[string]string{"prompt": "额度不足提醒", "quota": "$1.00", "link": "https://example.com/wallet"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgNotifyQuotaLowTitle)
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgNotifyQuotaLowEmail, map[string]any{
				"Prompt": "额度不足提醒", "Quota": "$1.00", "Link": "https://example.com/wallet",
			})
		},
	},
	{
		Type:       dto.NotifyTypeChannelUpdate,
		Audience:   AudienceAdmin,
		Title:      "渠道自动停用 / 恢复",
		Trigger:    "某条渠道被自动停用（上游连续失败触发自动禁用）或自动恢复启用时。",
		Recipients: "勾选了「渠道通知」的管理员（未设置时只有 root 收）",
		Channels:   []string{"站内消息", "邮件", "Webhook", "Bark", "Gotify"},
		RateLimit:  "每条渠道、每种状态单独计数，每个窗口最多 2 条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "name", Label: "渠道名称", Sample: "GLM (Frp Repost)"},
			{Name: "id", Label: "渠道 ID", Sample: "42"},
			{Name: "reason", Label: "停用原因（仅停用时有）", Sample: "401 Unauthorized"},
		},
		Sample: map[string]string{"name": "GLM (Frp Repost)", "id": "42", "reason": "401 Unauthorized"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgChannelNotifyDisabledSubject, map[string]any{
				"Name": "GLM (Frp Repost)", "Id": 42, "Reason": "401 Unauthorized",
			})
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgChannelNotifyDisabledContent, map[string]any{
				"Name": "GLM (Frp Repost)", "Id": 42, "Reason": "401 Unauthorized",
			})
		},
	},
	{
		Type:       dto.NotifyTypeChannelTest,
		Audience:   AudienceAdmin,
		Title:      "渠道测试完成",
		Trigger:    "定时或手动的全量渠道测试跑完，且这次测试被标记为需要通知时。",
		Recipients: "勾选了「渠道通知」的管理员",
		Channels:   []string{"站内消息", "邮件", "Webhook", "Bark", "Gotify"},
		RateLimit:  "每个窗口最多 2 条",
		Editable:   true,
		Vars:       []VarInfo{},
		Sample:     map[string]string{},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgChannelTestCompletedSubject)
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgChannelTestCompletedContent)
		},
	},
	{
		Type:       dto.NotifyTypeAccountProbe,
		Audience:   AudienceAdmin,
		Title:      "账户恢复探测失败",
		Trigger:    "某个账户被停用后，恢复探测把它所有绑定的渠道都试过一遍却没有一条通过。",
		Recipients: "所有启用中的管理员（站内消息强制送达）",
		Channels:   []string{"站内消息（强制）", "邮件", "Webhook", "Bark", "Gotify"},
		RateLimit:  "同一账户 24 小时内只提醒一次",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "account", Label: "账户名称", Sample: "OpenDesign"},
			{Name: "id", Label: "账户 ID", Sample: "45"},
			{Name: "failures", Label: "失败明细（每行一条）", Sample: "channel_id=10 err=400"},
		},
		Sample: map[string]string{"account": "OpenDesign", "id": "45", "failures": "channel_id=10 err=400"},
		DefaultSubject: func(lang string) string {
			return "账户恢复探测失败：OpenDesign (#45)"
		},
		DefaultBody: func(lang string) string {
			return "账户 OpenDesign (#45) 已停用，恢复探测把所有绑定渠道都试过了，没有一条通过：\nchannel_id=10 err=400\n\n账户会按各自间隔继续重试；请检查第一条渠道的模型是否已被上游下架，或账户凭证/额度是否需要更新。"
		},
	},
	{
		Type:       dto.NotifyTypeAccountStatus,
		Audience:   AudienceAdmin,
		Title:      "账户自动停用 / 恢复",
		Trigger:    "编码套餐等账户的自动控制判定为超限时自动停用，条件恢复后自动启用；只在状态真的改变时通知。",
		Recipients: "所有启用中的管理员（站内消息强制送达）",
		Channels:   []string{"站内消息（强制）", "邮件", "Webhook", "Bark", "Gotify"},
		RateLimit:  "每次状态变化发一条，每个窗口最多 2 条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "account", Label: "账户名称", Sample: "GLM (Frp Repost)"},
			{Name: "id", Label: "账户 ID", Sample: "42"},
			{Name: "status", Label: "新状态", Sample: "已停用"},
			{Name: "reason", Label: "判定原因", Sample: "5 小时窗口利用率 99%"},
			{Name: "channels", Label: "同步变更的渠道数", Sample: "3"},
		},
		Sample: map[string]string{"account": "GLM (Frp Repost)", "id": "42", "status": "已停用", "reason": "5 小时窗口利用率 99%", "channels": "3"},
		DefaultSubject: func(lang string) string {
			return "账户已自动停用：#42 GLM (Frp Repost)"
		},
		DefaultBody: func(lang string) string {
			return "账户 GLM (Frp Repost)（#42）已被自动控制停用。\n停用原因：5 小时窗口利用率 99%\n同步停用的渠道：3 个（仅限原本可用的渠道；手动禁用的渠道不受影响）。\n条件恢复后会自动启用。"
		},
	},
	{
		Type:       dto.NotifyTypeModelChange,
		Audience:   AudienceUser,
		Title:      "可用模型变化",
		Trigger:    "每天比对一次「用户组 → 被分配的模型组 → 模型组挂载的模型」，某一类的可用模型减少时通知该类用户；新增默认不推。",
		Recipients: "受影响用户组里的用户",
		Channels:   []string{"站内消息", "邮件"},
		RateLimit:  "每个用户每天最多 1 条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "group", Label: "用户组名称", Sample: "tier1"},
			{Name: "removed", Label: "不再可用的模型（逗号分隔）", Sample: "GLM-5.2, DeepSeek-V4-Pro"},
			{Name: "count", Label: "减少数量", Sample: "2"},
		},
		Sample: map[string]string{"group": "tier1", "removed": "GLM-5.2, DeepSeek-V4-Pro", "count": "2"},
		DefaultSubject: func(lang string) string {
			return "你的可用模型有变化"
		},
		DefaultBody: func(lang string) string {
			return "以下模型已不再对你的分组（tier1）开放：GLM-5.2, DeepSeek-V4-Pro（共 2 个）。\n\n如果你正在使用其中某个模型，请尽快把客户端或脚本切到别的模型。"
		},
	},
	{
		Type:       dto.NotifyTypeHealthDigest,
		Audience:   AudienceAdmin,
		Title:      "每日模型健康摘要",
		Trigger:    "每天定时汇总一次各模型的调用成功率，成功率跌破阈值或窗口内没有可用渠道时列出。",
		Recipients: "所有启用中的管理员",
		Channels:   []string{"站内消息（强制）", "邮件"},
		RateLimit:  "每天 1 条",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "summary", Label: "摘要正文（每个模型一行）", Sample: "GLM-5.2：成功率 62%（41/66）"},
			{Name: "date", Label: "统计日期", Sample: "2026-10-30"},
		},
		Sample: map[string]string{"summary": "GLM-5.2：成功率 62%（41/66）", "date": "2026-10-30"},
		DefaultSubject: func(lang string) string {
			return "每日模型健康摘要 · 2026-10-30"
		},
		DefaultBody: func(lang string) string {
			return "过去 24 小时的模型健康摘要：\n\nGLM-5.2：成功率 62%（41/66）"
		},
	},
	{
		Type:       "mail_verification",
		Audience:   AudienceUser,
		Title:      "邮箱验证码（注册 / 找回密码）",
		Trigger:    "用户请求邮箱验证码或密码重置时立即发送。",
		Recipients: "用户填写的邮箱",
		Channels:   []string{"邮件"},
		RateLimit:  "受邮箱验证码频控中间件限制，按 IP / 邮箱计数",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "code", Label: "验证码", Sample: "123456"},
			{Name: "minutes", Label: "有效期（分钟）", Sample: "10"},
		},
		RequiredVars: []string{"code"},
		Sample:       map[string]string{"code": "123456", "minutes": "10"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgEmailVerificationSubject, map[string]any{"SystemName": common.SystemName})
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgEmailVerificationGreeting, map[string]any{"SystemName": common.SystemName}) +
				" " + tr(lang, i18n.MsgEmailVerificationCode, map[string]any{"Code": "123456"}) +
				" " + tr(lang, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": 10})
		},
	},
	{
		Type:       "mail_password_reset",
		Audience:   AudienceUser,
		Title:      "密码重置链接",
		Trigger:    "用户走「忘记密码」流程时发送。",
		Recipients: "用户填写的邮箱",
		Channels:   []string{"邮件"},
		RateLimit:  "受邮箱验证码频控中间件限制",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "link", Label: "重置链接", Sample: "https://example.com/user/reset?token=***"},
			{Name: "minutes", Label: "有效期（分钟）", Sample: "30"},
		},
		RequiredVars: []string{"link"},
		Sample:       map[string]string{"link": "https://example.com/user/reset?token=***", "minutes": "30"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgEmailPasswordResetSubject, map[string]any{"SystemName": common.SystemName})
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgEmailPasswordResetLink, map[string]any{"Link": "https://example.com/reset?token=***"}) +
				" " + tr(lang, i18n.MsgEmailPasswordResetValidity, map[string]any{"Minutes": 30})
		},
	},
	{
		Type:       "mail_security_notice",
		Audience:   AudienceUser,
		Title:      "账户安全变更提醒",
		Trigger:    "改密码、改邮箱、启停 2FA 等安全相关操作成功后发送。",
		Recipients: "账户绑定的邮箱",
		Channels:   []string{"邮件"},
		RateLimit:  "与操作次数一致（不额外限流）",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "event", Label: "变更内容", Sample: "密码已修改"},
		},
		Sample: map[string]string{"event": "密码已修改"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgEmailSecurityNoticeSubject, map[string]any{"SystemName": common.SystemName})
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgEmailSecurityNoticeChanged, map[string]any{"Event": "密码已修改"}) +
				" " + tr(lang, i18n.MsgEmailSecurityNoticeAdvice)
		},
	},
	{
		Type:       "mail_binding",
		Audience:   AudienceUser,
		Title:      "邮箱绑定验证码",
		Trigger:    "用户绑定或更换邮箱时，向新邮箱（更换时同时向旧邮箱）发送验证码。",
		Recipients: "新邮箱（更换时含旧邮箱）",
		Channels:   []string{"邮件"},
		RateLimit:  "受邮箱验证码频控中间件限制",
		Editable:   true,
		Vars: []VarInfo{
			{Name: "code", Label: "验证码", Sample: "123456"},
			{Name: "minutes", Label: "有效期（分钟）", Sample: "10"},
		},
		RequiredVars: []string{"code"},
		Sample:       map[string]string{"code": "123456", "minutes": "10"},
		DefaultSubject: func(lang string) string {
			return tr(lang, i18n.MsgEmailBindingSubject, map[string]any{"SystemName": common.SystemName})
		},
		DefaultBody: func(lang string) string {
			return tr(lang, i18n.MsgEmailBindingNewIntro) +
				" " + tr(lang, i18n.MsgEmailBindingCode, map[string]any{"Code": "123456"}) +
				" " + tr(lang, i18n.MsgEmailBindingNewValidity, map[string]any{"Minutes": 10})
		},
	},
}

// tr 包一层 i18n：本地化资源未初始化（极早期调用/单测）时回落到 key，
// 不让一个文案问题把整份目录打成 500。
func tr(lang, key string, args ...map[string]any) (out string) {
	defer func() {
		if recover() != nil {
			out = key
		}
	}()
	return i18n.Translate(lang, key, args...)
}

// Catalog 返回全部通知类型的说明（顺序固定，便于界面稳定）。
func Catalog() []Descriptor {
	out := make([]Descriptor, len(descriptors))
	copy(out, descriptors)
	for i := range out {
		out[i].Mail = slices.Contains(out[i].Channels, "邮件")
	}
	return out
}

// DescriptorFor 按类型找说明。
func DescriptorFor(typ string) (Descriptor, bool) {
	typ = Category(typ)
	for _, d := range descriptors {
		if d.Type == typ {
			return d, true
		}
	}
	return Descriptor{}, false
}

// ---------------------------------------------------------------------------
// 校验
// ---------------------------------------------------------------------------

const (
	maxSubjectRunes = 200
	maxBodyRunes    = 4000
)

var (
	htmlTagPattern   = regexp.MustCompile(`<\s*/?\s*([A-Za-z][A-Za-z0-9]*)\s*([^>]*)>`)
	hrefAttrPattern  = regexp.MustCompile(`(?i)^href\s*=\s*("[^"]*"|'[^']*')$`)
	eventAttrPattern = regexp.MustCompile(`(?i)\son[a-z]+\s*=`)
)

var allowedHTMLTags = map[string]bool{
	"br": true, "b": true, "strong": true, "i": true, "em": true,
	"p": true, "a": true, "ul": true, "ol": true, "li": true,
	"hr": true, "code": true, "blockquote": true,
}

// ValidateOverride 校验一个覆盖值：类型可编辑、长度、占位符、HTML 白名单。
func ValidateOverride(typ string, ov Override) error {
	d, ok := DescriptorFor(typ)
	if !ok {
		return fmt.Errorf("未知的通知类型“%s”", typ)
	}
	if !d.Editable {
		return fmt.Errorf("“%s”的正文由系统生成，不支持改模板", d.Title)
	}
	if ov.Disabled && strings.HasPrefix(d.Type, "mail_") {
		// 验证码、密码重置、绑定、安全提醒都是事务性邮件：停掉等于把注册和找回密码弄坏
		return fmt.Errorf("“%s”是事务性邮件，不能整站停发", d.Title)
	}
	subject := strings.TrimSpace(ov.Subject)
	body := strings.TrimSpace(ov.Body)
	if utf8.RuneCountInString(subject) > maxSubjectRunes {
		return fmt.Errorf("主题不能超过 %d 个字符", maxSubjectRunes)
	}
	if utf8.RuneCountInString(body) > maxBodyRunes {
		return fmt.Errorf("正文不能超过 %d 个字符", maxBodyRunes)
	}
	allowed := d.varSet()
	// 只校验真的填了正文的模板：留空表示沿用内置文案，那份文案本来就带占位符
	if body != "" && len(d.RequiredVars) > 0 {
		// 验证码/重置链接是这类邮件唯一的价值，删掉等于把功能弄坏
		for _, required := range d.RequiredVars {
			if !strings.Contains(strings.ToLower(body), "{{"+strings.ToLower(required)+"}}") &&
				!strings.Contains(strings.ToLower(body), "{{ "+strings.ToLower(required)+" }}") {
				return fmt.Errorf("正文必须包含 {{%s}}，否则这封信送达后无法使用", required)
			}
		}
	}
	if err := validatePlaceholders(subject, allowed); err != nil {
		return fmt.Errorf("主题里的占位符有问题：%v", err)
	}
	if err := validatePlaceholders(body, allowed); err != nil {
		return fmt.Errorf("正文里的占位符有问题：%v", err)
	}
	return validateHTML(body)
}

func validatePlaceholders(text string, allowed map[string]bool) error {
	for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		if !allowed[m[1]] && !allowed[strings.ToLower(m[1])] {
			return fmt.Errorf("不支持占位符 {{%s}}", m[1])
		}
	}
	return nil
}

func validateHTML(body string) error {
	lower := strings.ToLower(body)
	for _, banned := range []string{"<script", "<style", "<iframe", "<object", "<embed", "javascript:"} {
		if strings.Contains(lower, banned) {
			return fmt.Errorf("正文不能包含 %s", banned)
		}
	}
	if eventAttrPattern.MatchString(body) {
		return fmt.Errorf("正文不能包含 on* 事件属性")
	}
	for _, tag := range htmlTagPattern.FindAllStringSubmatch(body, -1) {
		name := strings.ToLower(tag[1])
		if !allowedHTMLTags[name] {
			return fmt.Errorf("正文不支持 <%s> 标签（可用：br / b / strong / i / em / p / a / ul / ol / li / hr / code / blockquote）", name)
		}
		attrs := strings.TrimSuffix(strings.TrimSpace(tag[2]), "/")
		attrs = strings.TrimSpace(attrs)
		if attrs == "" {
			continue
		}
		if name != "a" || !hrefAttrPattern.MatchString(attrs) {
			return fmt.Errorf("正文的 <%s> 只允许在 a 标签上带 href 属性", name)
		}
	}
	return nil
}
