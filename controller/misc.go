package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/notification_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"strconv"

	"github.com/gin-gonic/gin"
)

func TestStatus(c *gin.Context) {
	err := model.PingDB()
	if err != nil {
		writeAccountStatusError(c, http.StatusServiceUnavailable, "Database connection failed")
		return
	}
	// 获取HTTP统计信息
	httpStats := middleware.GetStats()
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Server is running",
		"http_stats": httpStats,
	})
	return
}

func GetStatus(c *gin.Context) {

	cs := console_setting.GetConsoleSetting()
	passkeySetting := system_setting.PasskeySettingsSnapshot()
	// 发信通道状态要在拿 OptionMap 读锁之前算：EmailDeliveryConfigured 自己也会拿读锁，
	// RWMutex 读锁不可重入（有写锁排队时会死锁）
	emailDeliveryConfigured := common.EmailDeliveryConfigured()
	emailProviders := common.EmailProviderEntriesForDisplay()
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()

	legalSetting := system_setting.GetLegalSettings()

	data := gin.H{
		"version":            common.Version,
		"start_time":         common.StartTime,
		"email_verification": common.EmailVerificationEnabled,
		// 系统是否配了发信服务器：用户在个人设置里判断「邮件通知」是否真的发得出去
		"smtp_configured": emailDeliveryConfigured,
		// 逐条通道状态：任一条配好就算「已配置」，同时给出哪条在用
		"email_delivery": gin.H{
			"configured": emailDeliveryConfigured,
			"providers":  emailProviders,
		},
		"github_oauth":                   common.GitHubOAuthEnabled,
		"github_client_id":               common.GitHubClientId,
		"discord_oauth":                  system_setting.GetDiscordSettings().Enabled,
		"discord_client_id":              system_setting.GetDiscordSettings().ClientId,
		"linuxdo_oauth":                  common.LinuxDOOAuthEnabled,
		"linuxdo_client_id":              common.LinuxDOClientId,
		"linuxdo_minimum_trust_level":    common.LinuxDOMinimumTrustLevel,
		"linuxdo_refresh_enabled":        common.LinuxDoRefreshEnabled,
		"linuxdo_refresh_interval_hours": common.LinuxDoRefreshIntervalHours,
		"telegram_oauth":                 common.TelegramOAuthEnabled,
		"telegram_oauth_configured":      oauth.TelegramConfigurationError() == nil,
		"telegram_bot_name":              common.TelegramBotName,
		"theme":                          "default",
		"system_name":                    common.SystemName,
		"logo":                           service.SiteLogo(),
		"footer_html":                    common.Footer,
		// 全局背景图(液态玻璃主题等前端消费),由管理员在系统设置中配置
		"background_image": common.OptionMap["BackgroundImage"],
		// 背景图主色相（服务端保存背景图时算好）：前端直接读，取不到时为空串。
		"background_image_hue": common.OptionMap["BackgroundImageHue"],
		// 玻璃预设背景图遮罩强度,驯服明暗差异较大的照片
		"glass_mask_opacity": common.OptionMap["GlassMaskOpacity"],
		// 玻璃预设背景图整体亮度(系数,1 = 原样),与遮罩分开调节
		"glass_brightness": common.OptionMap["GlassBrightness"],
		// 玻璃预设背景图模糊强度(px,0 = 原图),与遮罩/亮度分开调节
		"glass_blur":     common.OptionMap["GlassBlur"],
		"wechat_qrcode":  common.WeChatAccountQRCodeImageURL,
		"wechat_login":   common.WeChatAuthEnabled,
		"server_address": system_setting.ServerAddress,
		// 专属 API 域母域列表（域名本身是公开信息）：前端据此判断站点是否已分域，
		// 并决定代码示例该给真实地址还是占位符。
		"api_domains":        append([]string{}, common.ApiDomains...),
		"api_domain_enforce": common.ApiDomainEnforce,
		// 对外接口开关：关掉的协议在客户端侧表现为 403 ENDPOINT_DISABLED，
		// 公开这几个布尔值让客户端先知道自己能调哪些接口。
		"endpoints":          operation_setting.EndpointSnapshot(),
		"turnstile_check":    common.TurnstileCheckEnabled,
		"turnstile_site_key": common.TurnstileSiteKey,
		"docs_link":          operation_setting.GetGeneralSetting().DocsLink,
		"quota_per_unit":     common.QuotaPerUnit,
		// 兼容旧前端：保留 display_in_currency，同时提供新的 quota_display_type
		"display_in_currency":           operation_setting.IsCurrencyDisplay(),
		"quota_display_type":            operation_setting.GetQuotaDisplayType(),
		"custom_currency_symbol":        operation_setting.GetGeneralSetting().CustomCurrencySymbol,
		"custom_currency_exchange_rate": operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate,
		"enable_batch_update":           common.BatchUpdateEnabled,
		"enable_drawing":                common.DrawingEnabled,
		"enable_task":                   common.TaskEnabled,
		"enable_data_export":            common.DataExportEnabled,
		"data_export_default_time":      common.DataExportDefaultTime,
		"default_collapse_sidebar":      common.DefaultCollapseSidebar,
		"mj_notify_enabled":             setting.MjNotifyEnabled,
		"chats":                         setting.Chats,
		"demo_site_enabled":             operation_setting.DemoSiteEnabled,
		"self_use_mode_enabled":         operation_setting.SelfUseModeEnabled,
		"affiliate_program_enabled":     operation_setting.AffiliateProgramEnabled,
		"register_enabled":              common.RegisterEnabled,
		"password_login_enabled":        common.PasswordLoginEnabled,
		"password_register_enabled":     common.PasswordRegisterEnabled,
		"invite_code_register_enabled":  common.InviteCodeRegisterEnabled,
		"invite_activation_enabled":     common.InviteCodeRegisterEnabled,
		// 人机校验是否实际生效（开关开着且难度非 0）。前端据此决定要不要出示校验浮窗：
		// 关着就直接放行，不必让用户先点一下再发现无事可做。
		"login_challenge_required":      common.LoginChallengeEnabled && common.ActivationPoWBitsEffective() > 0,
		"activation_challenge_required": common.InviteCodeRegisterEnabled && common.ActivationPoWBitsEffective() > 0,
		"default_use_auto_group":        setting.DefaultUseAutoGroup,

		"password_login_encryption_enabled": common.PasswordLoginEncryptionEnabled,

		"usd_exchange_rate": operation_setting.USDExchangeRate,
		"price":             operation_setting.Price,

		// 面板启用开关
		"api_info_enabled":            cs.ApiInfoEnabled,
		"uptime_kuma_enabled":         cs.UptimeKumaEnabled,
		"announcements_enabled":       cs.AnnouncementsEnabled,
		"announcement_popup_enabled":  cs.AnnouncementPopupEnabled,
		"announcement_popup_duration": cs.AnnouncementPopupDuration,
		"faq_enabled":                 cs.FAQEnabled,
		"system_load_enabled":         cs.SystemLoadEnabled,

		// 模块管理配置
		"HeaderNavModules":    common.OptionMap["HeaderNavModules"],
		"SidebarModulesAdmin": common.OptionMap["SidebarModulesAdmin"],

		"oidc_enabled":                system_setting.GetOIDCSettings().Enabled,
		"oidc_client_id":              system_setting.GetOIDCSettings().ClientId,
		"oidc_authorization_endpoint": system_setting.GetOIDCSettings().AuthorizationEndpoint,
		"oidc_display_name":           system_setting.GetOIDCSettings().GetEffectiveDisplayName(),
		"passkey_login":               passkeySetting.Enabled,
		"passkey_display_name":        passkeySetting.RPDisplayName,
		"passkey_rp_id":               passkeySetting.EffectiveRPID(),
		"passkey_rp_ids":              passkeySetting.RelyingPartyIDs(),
		"passkey_allow_insecure":      passkeySetting.AllowInsecureOrigin,
		"passkey_user_verification":   passkeySetting.UserVerification,
		"passkey_attachment":          passkeySetting.AttachmentPreference,
		"setup":                       constant.Setup,
		"user_agreement_enabled":      legalSetting.UserAgreement != "",
		"privacy_policy_enabled":      legalSetting.PrivacyPolicy != "",
		"quota_pool_enabled":          operation_setting.GetQuotaPoolSetting().Enabled,
		// 视觉兜底开启时，用户在概览页会看到提示：发图给不支持视觉的模型
		// 会被自动描述，可能产生额外扣费。
		"visual_fallback_enabled": operation_setting.GetVisualFallbackSetting().Enabled,
		"log_export_enabled":      operation_setting.GetLogSetting().UserExportEnabled,
		"log_max_range_days":      operation_setting.GetLogSetting().MaxRangeDays,
		"quota_remind_enabled":    common.QuotaRemindEnabled,
		"quota_remind_threshold":  common.QuotaRemindThreshold,
	}

	// 概览页系统负载（仅 CPU/内存占用率百分比）
	if systemStatus := common.GetSystemStatus(); systemStatus.MemoryTotal > 0 {
		data["system_load"] = gin.H{
			"cpu_usage":    systemStatus.CPUUsage,
			"memory_usage": systemStatus.MemoryUsage,
		}
	}

	// 根据启用状态注入可选内容
	if cs.ApiInfoEnabled {
		data["api_info"] = console_setting.GetApiInfo()
	}
	if cs.AnnouncementsEnabled {
		data["announcements"] = console_setting.GetAnnouncements()
	}
	if cs.FAQEnabled {
		data["faq"] = console_setting.GetFAQ()
	}

	// Add enabled custom OAuth providers
	customProviders := oauth.GetEnabledCustomProviders()
	if len(customProviders) > 0 {
		type CustomOAuthInfo struct {
			Id                    int    `json:"id"`
			Name                  string `json:"name"`
			Slug                  string `json:"slug"`
			Icon                  string `json:"icon"`
			ClientId              string `json:"client_id"`
			AuthorizationEndpoint string `json:"authorization_endpoint"`
			Scopes                string `json:"scopes"`
		}
		providersInfo := make([]CustomOAuthInfo, 0, len(customProviders))
		for _, p := range customProviders {
			config := p.GetConfig()
			providersInfo = append(providersInfo, CustomOAuthInfo{
				Id:                    config.Id,
				Name:                  config.Name,
				Slug:                  config.Slug,
				Icon:                  config.Icon,
				ClientId:              config.ClientId,
				AuthorizationEndpoint: config.AuthorizationEndpoint,
				Scopes:                config.Scopes,
			})
		}
		data["custom_oauth_providers"] = providersInfo
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
	return
}

func GetNotice(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	notice := common.OptionMap["Notice"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, notice)
}

func GetAbout(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	about := common.OptionMap["About"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, about)
}

func GetUserAgreement(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().UserAgreement)
}

func GetPrivacyPolicy(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().PrivacyPolicy)
}

func GetMidjourney(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    common.OptionMap["Midjourney"],
	})
	return
}

func GetHomePageContent(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	homePageContent := common.OptionMap["HomePageContent"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, homePageContent)
}

func SendEmailVerification(c *gin.Context) {
	email, err := service.ValidateAccountEmail(c.Query("email"))
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}

	if model.IsEmailAlreadyTaken(email) {
		common.ApiErrorT(c, "Email address is already in use")
		return
	}
	code := common.GenerateVerificationCode(6)
	common.RegisterVerificationCodeWithKey(email, code, common.EmailVerificationPurpose)
	// The address may not belong to an account yet, so the mail follows the
	// request language.
	systemName := map[string]any{"SystemName": common.SystemName}
	subject := i18n.T(c, i18n.MsgEmailVerificationSubject, systemName)
	content := fmt.Sprintf("<p>%s</p>"+
		"<p>%s</p>"+
		"<p>%s</p>",
		i18n.T(c, i18n.MsgEmailVerificationGreeting, systemName),
		i18n.T(c, i18n.MsgEmailVerificationCode, map[string]any{"Code": code}),
		i18n.T(c, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
	// 站点级模板覆盖：没配就沿用上面的内置文案（一个字节都不变）
	if overrideSubject, overrideBody := notification_setting.SystemOverride("mail_verification", map[string]string{
		"code":    code,
		"minutes": strconv.Itoa(common.VerificationValidMinutes),
	}); overrideSubject != "" || overrideBody != "" {
		if overrideSubject != "" {
			subject = overrideSubject
		}
		if overrideBody != "" {
			content = overrideBody
		}
	}
	err = common.SendEmail(subject, email, content)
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

func SendPasswordResetEmail(c *gin.Context) {
	email := model.NormalizeEmail(c.Query("email"))
	if err := common.Validate.Var(email, "required,email"); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if user, err := model.GetUniqueUserByEmail(email); err == nil {
		code := common.GenerateVerificationCode(0)
		common.RegisterVerificationCodeWithKey(email, code, common.PasswordResetPurpose)
		link := fmt.Sprintf("%s/user/reset?email=%s&token=%s", system_setting.ServerAddress, email, code)
		lang := user.GetSetting().Language
		if lang == "" {
			lang = i18n.StatedLang(c)
		}
		systemName := map[string]any{"SystemName": common.SystemName}
		linkParams := map[string]any{"Link": link}
		subject := i18n.Translate(lang, i18n.MsgEmailPasswordResetSubject, systemName)
		content := fmt.Sprintf("<p>%s</p>"+
			"<p>%s</p>"+
			"<p>%s </p>"+
			"<p>%s</p>",
			i18n.Translate(lang, i18n.MsgEmailPasswordResetGreeting, systemName),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetLink, linkParams),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetLinkFallback, linkParams),
			i18n.Translate(lang, i18n.MsgEmailPasswordResetValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
		// 站点级模板覆盖：{{link}} 是这类邮件唯一有用的东西，校验层已强制要求
		if overrideSubject, overrideBody := notification_setting.SystemOverride("mail_password_reset", map[string]string{
			"link":    link,
			"minutes": strconv.Itoa(common.VerificationValidMinutes),
		}); overrideSubject != "" || overrideBody != "" {
			if overrideSubject != "" {
				subject = overrideSubject
			}
			if overrideBody != "" {
				content = overrideBody
			}
		}
		err := common.SendEmail(subject, email, content)
		if err != nil {
			logger.LogError(c.Request.Context(), common.LogText("failed to send password reset email to %s: %s", email, err.Error()))
		}
	} else if err != nil && !errors.Is(err, model.ErrEmailNotFound) {
		logger.LogWarn(c.Request.Context(), common.LogText("skip password reset email for %s: %s", email, err.Error()))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

type PasswordResetRequest struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

func ResetPassword(c *gin.Context) {
	var req PasswordResetRequest
	err := json.NewDecoder(c.Request.Body).Decode(&req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	req.Email = model.NormalizeEmail(req.Email)
	if req.Email == "" || req.Token == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if !common.VerifyCodeWithKey(req.Email, req.Token, common.PasswordResetPurpose) {
		common.ApiErrorT(c, "Password reset link is invalid or has expired")
		return
	}
	password := common.GenerateVerificationCode(12)
	err = model.ResetUserPasswordByEmail(req.Email, password)
	if err != nil {
		if errors.Is(err, model.ErrEmailNotFound) || errors.Is(err, model.ErrEmailAmbiguous) {
			common.ApiErrorT(c, "Password reset link is invalid or has expired")
			return
		}
		common.ApiError(c, err)
		return
	}
	common.DeleteKey(req.Email, common.PasswordResetPurpose)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    password,
	})
	return
}
