// @muw-owned
package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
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
			Descriptor:     descriptor,
			Override:       overrides[descriptor.Type],
			DefaultSubject: descriptor.DefaultSubject(lang),
			DefaultBody:    descriptor.DefaultBody(lang),
			Stats:          stats[descriptor.Type],
		})
	}
	// 邮件通道当前是否真的配好了：模板改得再漂亮，没配发信也发不出去，页面要直说。
	common.OptionMapRWMutex.RLock()
	provider := common.OptionMap["EmailProvider"]
	resendKey := strings.TrimSpace(common.OptionMap["ResendApiKey"])
	common.OptionMapRWMutex.RUnlock()
	emailConfigured := (provider == "resend" && resendKey != "") || (provider != "resend" && common.SMTPServer != "")

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"types":            entries,
			"email_configured": emailConfigured,
			"email_provider":   provider,
		},
	})
}

type notifyTemplateUpdateRequest struct {
	Type     string `json:"type"`
	Disabled bool   `json:"disabled"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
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
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
