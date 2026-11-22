// @muw-owned
package controller

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/notification_setting"
	"github.com/gin-gonic/gin"
)

// notifyCatalogEntry 是「通知」设置页一行所需的一切：说明书 + 当前覆盖 + 默认文案 + 实际发送统计。
type notifyCatalogEntry struct {
	notification_setting.Descriptor
	Override       notification_setting.Override   `json:"override"`
	DefaultSubject string                          `json:"default_subject"`
	DefaultBody    string                          `json:"default_body"`
	Stats          model.UserNotificationTypeStats `json:"stats"`
	// 这类通知允许走哪些通道（没单独配过 = 站点开着的全部通道）。
	// 名字与 Descriptor.channels（展示用的中文通道名）区分开，别互相覆盖。
	AllowedChannels []string `json:"allowed_channels"`
}

// GetNotifyCatalog 返回站点所有通知类型。主题/正文按请求者的语言渲染默认值，
// 编辑器里能同时看到「默认长什么样」和「我改成了什么」。
func GetNotifyCatalog(c *gin.Context) {
	lang := i18n.StatedLang(c)
	overrides := notification_setting.Snapshot()
	stats := model.CountUserNotificationsByType()
	catalog := notification_setting.Catalog()
	entries := make([]notifyCatalogEntry, 0, len(catalog))
	for _, descriptor := range catalog {
		entries = append(entries, notifyCatalogEntry{
			Descriptor:      descriptor,
			Override:        overrides[descriptor.Type],
			DefaultSubject:  descriptor.DefaultSubject(lang),
			DefaultBody:     descriptor.DefaultBody(lang),
			Stats:           stats[descriptor.Type],
			AllowedChannels: notification_setting.TypeChannelsFor(descriptor.Type),
		})
	}
	// 邮件通道当前是否真的配好了：模板改得再漂亮，没配发信也发不出去，页面要直说。
	emailConfigured := common.EmailDeliveryConfigured()
	provider := ""
	if active := common.ActiveEmailProvider(); active != nil {
		provider = active.Type
	}

	channelStats := service.NotificationChannelStats()
	channelEntries := make([]notifyChannelEntry, 0, len(notification_setting.Channels()))
	for _, ch := range notification_setting.Channels() {
		channelEntries = append(channelEntries, notifyChannelEntry{
			Key:     ch.Key,
			Locked:  ch.Locked,
			Enabled: notification_setting.ChannelEnabled(ch.Key),
			Stats:   channelStats[ch.Key],
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"types":            entries,
			"recent_failures":  notification_setting.RecentDeliveryFailures(),
			"email_configured": emailConfigured,
			"email_provider":   provider,
			"channels":         channelEntries,
			"matrix_stats":     service.NotificationMatrixStats(),
			"email_shell":      notification_setting.EmailShellSnapshot(),
		},
	})
}

// notifyChannelEntry 是矩阵的一列：通道本身 + 站点开关 + 覆盖人数。
type notifyChannelEntry struct {
	Key     string                    `json:"key"`
	Locked  bool                      `json:"locked"`
	Enabled bool                      `json:"enabled"`
	Stats   service.NotifyChannelStat `json:"stats"`
}

type notifyTemplateUpdateRequest struct {
	Type     string `json:"type"`
	Disabled bool   `json:"disabled"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	// 该类型允许走的通道；nil = 不改。站内消息会被服务端补回来（不可取消）。
	Channels []string `json:"channels"`
}

// UpdateNotifyTemplate 保存单条通知的站点级覆盖。整条为空即删掉覆盖、回到内置文案。
func UpdateNotifyTemplate(c *gin.Context) {
	var request notifyTemplateUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	notifyType := notification_setting.Category(strings.TrimSpace(request.Type))
	override := notification_setting.Override{
		Disabled: request.Disabled,
		Subject:  strings.TrimSpace(request.Subject),
		Body:     strings.TrimSpace(request.Body),
	}
	if err := notification_setting.ValidateOverride(notifyType, override); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}

	current := notification_setting.Snapshot()
	if override.IsZero() {
		delete(current, notifyType)
	} else {
		current[notifyType] = override
	}
	encoded, err := notification_setting.EncodeOverrides(current)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Set("audit_option_key", notification_setting.OptionKey)
	if err := model.UpdateOption(notification_setting.OptionKey, encoded); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.Channels != nil {
		if err := saveNotifyTypeChannels(notifyType, request.Channels); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

// saveNotifyTypeChannels 保存「这类通知走哪些通道」。
// 一个都不勾 = 这类通知整类停发（含站内），与旧的「停用这类通知」等价：
// 所以这里同时把 override.disabled 标上，页面与统计仍能显示「已关闭」。
func saveNotifyTypeChannels(notifyType string, channels []string) error {
	clean := make([]string, 0, len(channels))
	for _, channel := range channels {
		channel = strings.TrimSpace(channel)
		if channel == "" {
			continue
		}
		if !notification_setting.IsChannel(channel) {
			return common.NewMessage("Unknown notification channel: {{channel}}", map[string]any{"channel": channel})
		}
		if !slices.Contains(clean, channel) {
			clean = append(clean, channel)
		}
	}

	next := notification_setting.TypeChannelsSnapshot()
	next[notifyType] = clean
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := model.UpdateOption(notification_setting.TypeChannelsOptionKey, string(encoded)); err != nil {
		return err
	}

	// 通道清空即整类停发：把 override 的开关同步过去（模板内容保持不动）
	current := notification_setting.Snapshot()
	override := current[notifyType]
	if override.Disabled != (len(clean) == 0) {
		override.Disabled = len(clean) == 0
		current[notifyType] = override
		payload, err := notification_setting.EncodeOverrides(current)
		if err != nil {
			return err
		}
		return model.UpdateOption(notification_setting.OptionKey, payload)
	}
	return nil
}

type notifyChannelUpdateRequest struct {
	Channels map[string]bool `json:"channels"`
}

// UpdateNotifyChannels 保存「整条通道」的站点开关：关掉的通道对所有类型、所有用户都不再投递。
func UpdateNotifyChannels(c *gin.Context) {
	var request notifyChannelUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.Channels == nil {
		common.ApiErrorMsg(c, "缺失通道配置")
		return
	}
	encoded, err := notification_setting.EncodeChannelStates(request.Channels)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	c.Set("audit_option_key", notification_setting.ChannelsOptionKey)
	if err := model.UpdateOption(notification_setting.ChannelsOptionKey, encoded); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

// GetNotifyAccounts 返回「按用户」的通知配置列表：一行一个用户，带全部通道状态。
func GetNotifyAccounts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	total, items, summary := service.NotificationAccounts(service.NotifyAccountsQuery{
		Keyword:    c.Query("keyword"),
		Activated:  c.Query("activated"),
		Channel:    c.Query("channel"),
		Configured: c.Query("configured"),
		Page:       page,
		Size:       size,
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{
		"total":   total,
		"items":   items,
		"summary": summary,
	}})
}

// DeliverNotifyNotice 给指定用户投递自定义通知（站内消息 / 邮件）。
func DeliverNotifyNotice(c *gin.Context) {
	var request service.AdminNoticeRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := service.DeliverAdminNotice(request)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	recordManageAudit(c, "option.notification_deliver", map[string]any{
		"count":     result.Delivered,
		"requested": result.Requested,
		"skipped":   result.SkippedTotal,
		"channels":  strings.Join(result.Channels, ","),
		"title":     auditShortText(request.Title, 80),
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": result})
}

// auditShortText 截断审计里记录的标题，避免把整段正文写进日志。
func auditShortText(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

type notifyEmailShellUpdateRequest struct {
	Enabled bool   `json:"enabled"`
	Accent  string `json:"accent"`
	LogoURL string `json:"logo_url"`
	Header  string `json:"header"`
	Footer  string `json:"footer"`
}

// UpdateNotifyEmailShell 保存邮件全局外壳（所有出站邮件共用）。
func UpdateNotifyEmailShell(c *gin.Context) {
	var request notifyEmailShellUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	shell := notification_setting.EmailShell{
		Enabled: request.Enabled,
		Accent:  request.Accent,
		LogoURL: request.LogoURL,
		Header:  request.Header,
		Footer:  request.Footer,
	}
	encoded, err := notification_setting.EncodeEmailShell(shell)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	c.Set("audit_option_key", notification_setting.EmailShellOptionKey)
	if err := model.UpdateOption(notification_setting.EmailShellOptionKey, encoded); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

// GetNotifyChannelUsers 返回某条通道的用户名单（管理员用：这条通道开了几个人、是哪些人）。
func GetNotifyChannelUsers(c *gin.Context) {
	channel := strings.TrimSpace(c.Query("channel"))
	if !notification_setting.IsChannel(channel) {
		common.ApiErrorMsg(c, "未知的通知通道")
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	total, items := service.NotificationChannelUsers(channel, c.Query("keyword"), page, size)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"total": total,
			"page":  page,
			"size":  size,
			"items": items,
		},
	})
}

// GetUserNotifyProfile 供管理员查看单个用户配了哪些通道、哪些类型走哪些通道（只读）。
func GetUserNotifyProfile(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	profile := service.LoadUserNotifyProfile(userId)
	if profile == nil {
		common.ApiErrorMsg(c, "用户不存在")
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": profile})
}

// GetSelfNotifyProfile 给个人设置页：我能配哪些通知类型、每条类型当前走哪些通道。
func GetSelfNotifyProfile(c *gin.Context) {
	userId := c.GetInt("id")
	profile := service.LoadUserNotifyProfile(userId)
	if profile == nil {
		common.ApiErrorMsg(c, "用户不存在")
		return
	}
	role := c.GetInt("role")
	types := make([]notifySelfType, 0, len(notification_setting.Catalog()))
	for _, descriptor := range notification_setting.Catalog() {
		if descriptor.Audience == notification_setting.AudienceAdmin && role < common.RoleAdminUser {
			continue
		}
		types = append(types, notifySelfType{
			Type:       descriptor.Type,
			Title:      descriptor.Title,
			Audience:   descriptor.Audience,
			Trigger:    descriptor.Trigger,
			Recipients: descriptor.Recipients,
			Editable:   descriptor.Editable,
			Channels:   profile.Effective[descriptor.Type],
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"types":        types,
			"channels":     profile.Channels,
			"notify_types": profile.NotifyTypes,
			"matrix":       profile.Matrix,
		},
	})
}

// notifySelfType 是个人设置矩阵的一行。
type notifySelfType struct {
	Type       string   `json:"type"`
	Title      string   `json:"title"`
	Audience   string   `json:"audience"`
	Trigger    string   `json:"trigger"`
	Recipients string   `json:"recipients"`
	Editable   bool     `json:"editable"`
	Channels   []string `json:"channels"`
}

type notifyTestRequest struct {
	Type string `json:"type"`
}

// SendNotifyTestEmail 用当前模板给管理员自己发一封测试邮件。
// 配完发信商能不能真的发出去，只能靠这个按钮自证——等第一个真人来注册太晚了。
func SendNotifyTestEmail(c *gin.Context) {
	var request notifyTestRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	notifyType := notification_setting.Category(strings.TrimSpace(request.Type))
	descriptor, ok := notification_setting.DescriptorFor(notifyType)
	if !ok {
		common.ApiErrorMsg(c, "未知的通知类型")
		return
	}
	user, err := model.GetUserById(c.GetInt("id"), false)
	if err != nil || user == nil {
		common.ApiError(c, err)
		return
	}
	// 收件地址与真实投递同一口径：先看通知邮箱，再回落到账号邮箱。
	// 站点允许不绑邮箱使用，只认账号邮箱会让这类管理员永远发不出测试信。
	to := strings.TrimSpace(user.GetSetting().NotificationEmail)
	if to == "" {
		to = strings.TrimSpace(user.NotificationEmail())
	}
	if to == "" {
		common.ApiErrorMsg(c, "当前账号既没有通知邮箱也没有绑定邮箱，无法接收测试邮件")
		return
	}

	sample := descriptor.Sample
	if sample == nil {
		sample = map[string]string{}
	}
	subject := descriptor.DefaultSubject(i18n.StatedLang(c))
	body := descriptor.DefaultBody(i18n.StatedLang(c))
	if overrideSubject, overrideBody := notification_setting.SystemOverride(notifyType, sample); overrideSubject != "" || overrideBody != "" {
		if overrideSubject != "" {
			subject = overrideSubject
		}
		if overrideBody != "" {
			body = overrideBody
		}
	}
	if err := common.SendEmail(subject, to, body); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
