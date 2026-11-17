package model

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/notification_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/performance_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"gorm.io/gorm"
)

type Option struct {
	Key   string `json:"key" gorm:"primaryKey"`
	Value string `json:"value"`
}

func AllOption() ([]*Option, error) {
	var options []*Option
	var err error
	err = DB.Find(&options).Error
	return options, err
}

func InitOptionMap() {
	common.OptionMapRWMutex.Lock()
	common.OptionMap = make(map[string]string)

	// 添加原有的系统配置
	common.OptionMap["FileUploadPermission"] = strconv.Itoa(common.FileUploadPermission)
	common.OptionMap["FileDownloadPermission"] = strconv.Itoa(common.FileDownloadPermission)
	common.OptionMap["ImageUploadPermission"] = strconv.Itoa(common.ImageUploadPermission)
	common.OptionMap["ImageDownloadPermission"] = strconv.Itoa(common.ImageDownloadPermission)
	common.OptionMap["PasswordLoginEnabled"] = strconv.FormatBool(common.PasswordLoginEnabled)
	common.OptionMap["PasswordRegisterEnabled"] = strconv.FormatBool(common.PasswordRegisterEnabled)
	common.OptionMap["EmailVerificationEnabled"] = strconv.FormatBool(common.EmailVerificationEnabled)
	common.OptionMap["GitHubOAuthEnabled"] = strconv.FormatBool(common.GitHubOAuthEnabled)
	common.OptionMap["LinuxDOOAuthEnabled"] = strconv.FormatBool(common.LinuxDOOAuthEnabled)
	common.OptionMap["LinuxDOBlacklist"] = common.SerializeLinuxDOBlacklist()
	common.OptionMap["LinuxDoRefreshEnabled"] = strconv.FormatBool(common.LinuxDoRefreshEnabled)
	common.OptionMap["LinuxDoRefreshIntervalHours"] = strconv.Itoa(common.LinuxDoRefreshIntervalHours)
	common.OptionMap["TelegramOAuthEnabled"] = strconv.FormatBool(common.TelegramOAuthEnabled)
	common.OptionMap["WeChatAuthEnabled"] = strconv.FormatBool(common.WeChatAuthEnabled)
	common.OptionMap["TurnstileCheckEnabled"] = strconv.FormatBool(common.TurnstileCheckEnabled)
	common.OptionMap["RegisterEnabled"] = strconv.FormatBool(common.RegisterEnabled)
	common.OptionMap["MaxUserCount"] = strconv.Itoa(common.MaxUserCount)
	common.OptionMap["AutomaticDisableChannelEnabled"] = strconv.FormatBool(common.AutomaticDisableChannelEnabled)
	common.OptionMap["AutomaticEnableChannelEnabled"] = strconv.FormatBool(common.AutomaticEnableChannelEnabled)
	common.OptionMap["LogConsumeEnabled"] = strconv.FormatBool(common.LogConsumeEnabled)
	common.OptionMap["DisplayInCurrencyEnabled"] = strconv.FormatBool(common.DisplayInCurrencyEnabled)
	common.OptionMap["DisplayTokenStatEnabled"] = strconv.FormatBool(common.DisplayTokenStatEnabled)
	common.OptionMap["DrawingEnabled"] = strconv.FormatBool(common.DrawingEnabled)
	common.OptionMap["TaskEnabled"] = strconv.FormatBool(common.TaskEnabled)
	common.OptionMap["TaskPluginEnabled"] = strconv.FormatBool(constant.TaskPluginEnabled)
	jsplugin.DefaultRegistry.SetEnabled(constant.TaskPluginEnabled)
	common.OptionMap[setting.TaskPluginMarketplaceSourcesKey] = setting.TaskPluginMarketplaceSources2JsonString()
	common.OptionMap[setting.TaskPluginDisabledFactoryKeysKey] = "[]"
	jsplugin.DefaultRegistry.SetDisabledFactoryKeys(nil)
	common.OptionMap["DataExportEnabled"] = strconv.FormatBool(common.DataExportEnabled)
	common.OptionMap["ChannelDisableThreshold"] = strconv.FormatFloat(common.ChannelDisableThreshold, 'f', -1, 64)
	common.OptionMap["EmailDomainRestrictionEnabled"] = strconv.FormatBool(common.EmailDomainRestrictionEnabled)
	common.OptionMap["EmailAliasRestrictionEnabled"] = strconv.FormatBool(common.EmailAliasRestrictionEnabled)
	common.OptionMap["EmailDomainWhitelist"] = strings.Join(common.EmailDomainWhitelist, ",")
	common.OptionMap["SMTPServer"] = ""
	common.OptionMap["EmailProvider"] = "smtp"
	common.OptionMap["ResendApiKey"] = ""
	common.OptionMap["ResendFrom"] = ""
	common.OptionMap[common.EmailProvidersOptionKey] = ""
	common.OptionMap["SMTPFrom"] = ""
	common.OptionMap["SMTPPort"] = strconv.Itoa(common.SMTPPort)
	common.OptionMap["SMTPAccount"] = ""
	common.OptionMap["SMTPToken"] = ""
	common.OptionMap["SMTPSSLEnabled"] = strconv.FormatBool(common.SMTPSSLEnabled)
	common.OptionMap["SMTPStartTLSEnabled"] = strconv.FormatBool(common.SMTPStartTLSEnabled)
	common.OptionMap["SMTPInsecureSkipVerify"] = strconv.FormatBool(common.SMTPInsecureSkipVerify)
	common.OptionMap["SMTPForceAuthLogin"] = strconv.FormatBool(common.SMTPForceAuthLogin)
	common.OptionMap["Notice"] = ""
	common.OptionMap["About"] = ""
	common.OptionMap["HomePageContent"] = ""
	common.OptionMap["HomePageThemes"] = "[]"
	common.OptionMap["HomePageTheme"] = "default"
	common.OptionMap["HomePageManual"] = "{}"
	common.OptionMap["Footer"] = common.Footer
	common.OptionMap["SystemName"] = common.SystemName
	common.OptionMap["Logo"] = common.Logo
	// 全局背景图,默认空;前端玻璃预设通过 --app-bg-photo 消费
	common.OptionMap["BackgroundImage"] = ""
	// 玻璃预设背景图遮罩强度(0~0.95 小数串),用于驯服明暗差异较大的照片
	common.OptionMap["GlassMaskOpacity"] = "0.35"
	// 玻璃预设背景图整体亮度(系数,1 = 原样),与遮罩分开调节
	common.OptionMap["GlassBrightness"] = "1"
	// 玻璃预设背景图模糊强度(px,0 = 原图),与遮罩/亮度分开调节
	common.OptionMap["GlassBlur"] = "18"
	common.OptionMap["ServerAddress"] = ""
	common.OptionMap["TaskPublicAddress"] = system_setting.TaskPublicAddress
	common.OptionMap["WorkerUrl"] = system_setting.WorkerUrl
	common.OptionMap["WorkerValidKey"] = system_setting.WorkerValidKey
	common.OptionMap["WorkerAllowHttpImageRequestEnabled"] = strconv.FormatBool(system_setting.WorkerAllowHttpImageRequestEnabled)
	common.OptionMap["PayAddress"] = ""
	common.OptionMap["CustomCallbackAddress"] = ""
	common.OptionMap["EpayId"] = ""
	common.OptionMap["EpayKey"] = ""
	common.OptionMap["Price"] = strconv.FormatFloat(operation_setting.Price, 'f', -1, 64)
	common.OptionMap["USDExchangeRate"] = strconv.FormatFloat(operation_setting.USDExchangeRate, 'f', -1, 64)
	common.OptionMap["MinTopUp"] = strconv.Itoa(operation_setting.MinTopUp)
	common.OptionMap["TopupGroupRatio"] = common.TopupGroupRatio2JSONString()
	common.OptionMap["Chats"] = setting.Chats2JsonString()
	common.OptionMap["AutoGroups"] = setting.AutoGroups2JsonString()
	common.OptionMap["DefaultUseAutoGroup"] = strconv.FormatBool(setting.DefaultUseAutoGroup)
	common.OptionMap["MaxTokenAutoGroups"] = strconv.Itoa(setting.GetMaxTokenAutoGroups())
	common.OptionMap["PayMethods"] = operation_setting.PayMethods2JsonString()
	common.OptionMap["GitHubClientId"] = ""
	common.OptionMap["GitHubClientSecret"] = ""
	common.OptionMap["TelegramBotToken"] = ""
	common.OptionMap["TelegramBotName"] = ""
	common.OptionMap["WeChatServerAddress"] = ""
	common.OptionMap["WeChatServerToken"] = ""
	common.OptionMap["WeChatAccountQRCodeImageURL"] = ""
	common.OptionMap["TurnstileSiteKey"] = ""
	common.OptionMap["TurnstileSecretKey"] = ""
	common.OptionMap["QuotaForNewUser"] = strconv.Itoa(common.QuotaForNewUser)
	common.OptionMap["QuotaForInviter"] = strconv.Itoa(common.QuotaForInviter)
	common.OptionMap["QuotaForInvitee"] = strconv.Itoa(common.QuotaForInvitee)
	common.OptionMap["DefaultUserGroup"] = common.DefaultUserGroup
	common.OptionMap["UserPreferencePolicy"] = common.UserPreferencePolicy2JSONString()
	common.OptionMap["QuotaRemindEnabled"] = strconv.FormatBool(common.QuotaRemindEnabled)
	common.OptionMap["QuotaRemindThreshold"] = strconv.Itoa(common.QuotaRemindThreshold)
	common.OptionMap["PreConsumedQuota"] = strconv.Itoa(common.PreConsumedQuota)
	common.OptionMap["InviteTrapGraceSeconds"] = strconv.Itoa(common.DefaultInviteTrapGraceSeconds)
	common.OptionMap["PoWChallengeBits"] = strconv.Itoa(common.DefaultActivationPoWBits)
	common.OptionMap["LoginChallengeEnabled"] = strconv.FormatBool(common.LoginChallengeEnabled)
	common.OptionMap["ActivationHoneypotEnabled"] = strconv.FormatBool(common.ActivationHoneypotEnabled)
	common.OptionMap["ModelRequestRateLimitCount"] = strconv.Itoa(setting.ModelRequestRateLimitCount)
	common.OptionMap["ModelRequestRateLimitDurationMinutes"] = strconv.Itoa(setting.ModelRequestRateLimitDurationMinutes)
	common.OptionMap["ModelRequestRateLimitSuccessCount"] = strconv.Itoa(setting.ModelRequestRateLimitSuccessCount)
	common.OptionMap["ModelRequestRateLimitGroup"] = setting.ModelRequestRateLimitGroup2JSONString()
	common.OptionMap["ModelRatio"] = ratio_setting.ModelRatio2JSONString()
	common.OptionMap["ModelPrice"] = ratio_setting.ModelPrice2JSONString()
	common.OptionMap["CacheRatio"] = ratio_setting.CacheRatio2JSONString()
	common.OptionMap["CreateCacheRatio"] = ratio_setting.CreateCacheRatio2JSONString()
	common.OptionMap["GroupRatio"] = ratio_setting.GroupRatio2JSONString()
	common.OptionMap["GroupGroupRatio"] = ratio_setting.GroupGroupRatio2JSONString()
	common.OptionMap["UserUsableGroups"] = setting.UserUsableGroups2JSONString()
	common.OptionMap["GroupDescriptions"] = setting.GroupDescriptions2JSONString()
	common.OptionMap["CompletionRatio"] = ratio_setting.CompletionRatio2JSONString()
	common.OptionMap["ImageRatio"] = ratio_setting.ImageRatio2JSONString()
	common.OptionMap["AudioRatio"] = ratio_setting.AudioRatio2JSONString()
	common.OptionMap["AudioCompletionRatio"] = ratio_setting.AudioCompletionRatio2JSONString()
	common.OptionMap["TopUpLink"] = common.TopUpLink
	//common.OptionMap["ChatLink"] = common.ChatLink
	//common.OptionMap["ChatLink2"] = common.ChatLink2
	common.OptionMap["QuotaPerUnit"] = strconv.FormatFloat(common.QuotaPerUnit, 'f', -1, 64)
	common.OptionMap["RetryTimes"] = strconv.Itoa(common.RetryTimes)
	common.OptionMap["ChannelCooldownEnabled"] = strconv.FormatBool(common.ChannelCooldownEnabled)
	common.OptionMap["ChannelCooldownThreshold"] = strconv.Itoa(common.ChannelCooldownThreshold)
	common.OptionMap["ChannelCooldownSeconds"] = strconv.Itoa(common.ChannelCooldownSeconds)
	common.OptionMap["RateLimitRetryBackoffEnabled"] = strconv.FormatBool(common.RateLimitRetryBackoffEnabled)
	common.OptionMap["RateLimitRetryBackoffBaseMS"] = strconv.Itoa(common.RateLimitRetryBackoffBaseMS)
	common.OptionMap["RateLimitRetryBackoffMaxMS"] = strconv.Itoa(common.RateLimitRetryBackoffMaxMS)
	common.OptionMap["RateLimitRetryBackoffJitterPct"] = strconv.Itoa(common.RateLimitRetryBackoffJitterPct)
	common.OptionMap["DataExportInterval"] = strconv.Itoa(common.DataExportInterval)
	common.OptionMap["DataExportDefaultTime"] = common.DataExportDefaultTime
	common.OptionMap["DefaultCollapseSidebar"] = strconv.FormatBool(common.DefaultCollapseSidebar)
	common.OptionMap["MjNotifyEnabled"] = strconv.FormatBool(setting.MjNotifyEnabled)
	common.OptionMap["MjAccountFilterEnabled"] = strconv.FormatBool(setting.MjAccountFilterEnabled)
	common.OptionMap["MjModeClearEnabled"] = strconv.FormatBool(setting.MjModeClearEnabled)
	common.OptionMap["MjForwardUrlEnabled"] = strconv.FormatBool(setting.MjForwardUrlEnabled)
	common.OptionMap["MjActionCheckSuccessEnabled"] = strconv.FormatBool(setting.MjActionCheckSuccessEnabled)
	common.OptionMap["CheckSensitiveEnabled"] = strconv.FormatBool(setting.CheckSensitiveEnabled)
	common.OptionMap["DemoSiteEnabled"] = strconv.FormatBool(operation_setting.DemoSiteEnabled)
	common.OptionMap["SelfUseModeEnabled"] = strconv.FormatBool(operation_setting.SelfUseModeEnabled)
	common.OptionMap["UpdateCheckDevChannelEnabled"] = strconv.FormatBool(operation_setting.UpdateCheckDevChannelEnabled)
	common.OptionMap["AffiliateProgramEnabled"] = strconv.FormatBool(operation_setting.AffiliateProgramEnabled)
	common.OptionMap["ModelRequestRateLimitEnabled"] = strconv.FormatBool(setting.ModelRequestRateLimitEnabled)
	common.OptionMap["CheckSensitiveOnPromptEnabled"] = strconv.FormatBool(setting.CheckSensitiveOnPromptEnabled)
	common.OptionMap["StopOnSensitiveEnabled"] = strconv.FormatBool(setting.StopOnSensitiveEnabled)
	common.OptionMap["SensitiveWords"] = setting.SensitiveWordsToString()
	common.OptionMap["StreamCacheQueueLength"] = strconv.Itoa(setting.StreamCacheQueueLength)
	common.OptionMap["PlaygroundImageTTLDays"] = strconv.Itoa(setting.PlaygroundImageTTLDays)
	common.OptionMap["PlaygroundImageMaxCountPerUser"] = strconv.Itoa(setting.PlaygroundImageMaxCountPerUser)
	common.OptionMap["PlaygroundImageMaxTotalMBPerUser"] = strconv.Itoa(setting.PlaygroundImageMaxTotalBytesPerUser >> 20)
	common.OptionMap["PlaygroundImageMaxPermanentPerUser"] = strconv.Itoa(setting.PlaygroundImageMaxPermanentPerUser)
	common.OptionMap["UserSpaceInitialMB"] = strconv.Itoa(setting.UserSpaceInitialMB)
	common.OptionMap["UserSpacePurchaseRatio"] = strconv.FormatFloat(setting.UserSpacePurchaseRatio, 'f', -1, 64)
	common.OptionMap["UserSpaceMaxPurchaseMB"] = strconv.Itoa(setting.UserSpaceMaxPurchaseMB)
	common.OptionMap["UserSpaceMaxPurchasedMB"] = strconv.Itoa(setting.UserSpaceMaxPurchasedMB)
	common.OptionMap["UserSpaceGlobalMaxMB"] = strconv.Itoa(setting.UserSpaceGlobalMaxMB)
	common.OptionMap["AutomaticDisableKeywords"] = operation_setting.AutomaticDisableKeywordsToString()
	common.OptionMap["AutomaticDisableStatusCodes"] = operation_setting.AutomaticDisableStatusCodesToString()
	common.OptionMap["AutomaticRetryStatusCodes"] = operation_setting.AutomaticRetryStatusCodesToString()
	common.OptionMap["ExposeRatioEnabled"] = strconv.FormatBool(ratio_setting.IsExposeRatioEnabled())
	common.OptionMap["SubscriptionMaxSimultaneous"] = strconv.Itoa(common.SubscriptionMaxSimultaneous)
	if apiDomainsJSON, err := common.Marshal(common.ApiDomains); err == nil {
		common.OptionMap["ApiDomains"] = string(apiDomainsJSON)
	}
	common.OptionMap["ApiDomain"] = common.ApiDomain
	common.OptionMap["ApiDomainEnforce"] = strconv.FormatBool(common.ApiDomainEnforce)
	common.OptionMap["SubscriptionAutoRenewEnabled"] = strconv.FormatBool(common.SubscriptionAutoRenewEnabled)
	common.OptionMap["SubscriptionPriorityEnabled"] = strconv.FormatBool(common.SubscriptionPriorityEnabled)
	common.OptionMap["SubscriptionGroupUpgradeEnabled"] = strconv.FormatBool(common.SubscriptionGroupUpgradeEnabled)
	common.OptionMap["SubscriptionExclusiveGroupEnabled"] = strconv.FormatBool(common.SubscriptionExclusiveGroupEnabled)
	common.OptionMap["SubscriptionGroupPriorities"] = SubscriptionGroupPriorities2JSONString()

	// IP 维度限流（Critical / Global API / Global Web），支持设置页热生效
	common.OptionMap["CriticalRateLimitEnable"] = strconv.FormatBool(common.CriticalRateLimitEnable)
	common.OptionMap["CriticalRateLimitNum"] = strconv.Itoa(common.CriticalRateLimitNum)
	common.OptionMap["CriticalRateLimitDuration"] = strconv.FormatInt(common.CriticalRateLimitDuration, 10)
	common.OptionMap["GlobalApiRateLimitEnable"] = strconv.FormatBool(common.GlobalApiRateLimitEnable)
	common.OptionMap["GlobalApiRateLimitNum"] = strconv.Itoa(common.GlobalApiRateLimitNum)
	common.OptionMap["GlobalApiRateLimitDuration"] = strconv.FormatInt(common.GlobalApiRateLimitDuration, 10)
	common.OptionMap["GlobalWebRateLimitEnable"] = strconv.FormatBool(common.GlobalWebRateLimitEnable)
	common.OptionMap["GlobalWebRateLimitNum"] = strconv.Itoa(common.GlobalWebRateLimitNum)
	common.OptionMap["GlobalWebRateLimitDuration"] = strconv.FormatInt(common.GlobalWebRateLimitDuration, 10)

	// 自动添加所有注册的模型配置
	modelConfigs := config.GlobalConfig.ExportAllConfigs()
	maps.Copy(common.OptionMap, modelConfigs)

	common.OptionMapRWMutex.Unlock()
	loadOptionsFromDatabase()
	// 模型组/四层限速：把现有"分组限速"并入模型组维度，并建好限速缓存。
	if DB != nil {
		EnsureEmailProvidersMaterialized()
		if err := MigrateLegacyRateLimits(DB); err != nil {
			common.SysLog("迁移老的限速设置失败: " + err.Error())
		}
		if err := RefreshRateLimitCache(); err != nil {
			common.SysLog("刷新限速缓存失败: " + err.Error())
		}
	}

}

func loadOptionsFromDatabase() {
	requestPolicyOptionMutex.Lock()
	defer requestPolicyOptionMutex.Unlock()
	defer func() {
		if err := refreshRequestPolicySnapshot(); err != nil {
			common.SysError(common.LogText("invalid request policy: %s", err.Error()))
		}
	}()
	passkeyOptionMutex.Lock()
	defer passkeyOptionMutex.Unlock()
	options, _ := AllOption()
	passkeyOptions := make(map[string]string)
	for _, option := range options {
		if IsPasskeyDomainOption(option.Key) {
			passkeyOptions[option.Key] = option.Value
			continue
		}
		err := updateOptionMap(option.Key, option.Value)
		if err != nil {
			common.SysLog(common.LogText("failed to update option map: %s", err.Error()))
		}
	}
	applyPasskeyDomainOptions(passkeyOptions)
	// 旧单值字段过渡：新键尚未配置时沿用 ApiDomain，避免升级后专属域失效。
	if len(common.ApiDomains) == 0 && common.ApiDomain != "" {
		common.ApiDomains = []string{common.ApiDomain}
	}
}

func SyncOptions(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		common.SysLog(common.LogText("syncing options from database"))
		loadOptionsFromDatabase()
	}
}

func validateOptionValue(key string, value string) error {
	if key == legacyAccessTokenRetireAtKey {
		return errLegacyRetireAtReadOnly
	}
	if err := operation_setting.ValidateQuotaOption(key, value); err != nil {
		return err
	}
	if key == "EmailProvider" || key == "ResendApiKey" || key == "ResendFrom" {
		if key == "EmailProvider" && value != "smtp" && value != "resend" {
			return common.NewMessage("Email sending method must be SMTP or Resend")
		}
		common.OptionMapRWMutex.RLock()
		settings := map[string]string{
			"EmailProvider": common.OptionMap["EmailProvider"],
			"ResendApiKey":  common.OptionMap["ResendApiKey"],
			"ResendFrom":    common.OptionMap["ResendFrom"],
		}
		common.OptionMapRWMutex.RUnlock()
		settings[key] = value
		// While Resend is the active method, a change must keep settings it can
		// send with. Inactive drafts are checked when Resend is turned on.
		if settings["EmailProvider"] == "resend" {
			return common.ValidateResendConfiguration(settings["ResendApiKey"], settings["ResendFrom"])
		}
	}
	if key == common.EmailProvidersOptionKey {
		return common.ValidateEmailProviders(value)
	}
	if key == "ResendKeyConfigured" {
		return common.NewMessage("Resend key configuration status is read-only")
	}
	if key == notification_setting.ChannelsOptionKey {
		if _, err := notification_setting.ParseChannelStates(value); err != nil {
			return err
		}
	}
	if key == notification_setting.TypeChannelsOptionKey {
		if _, err := notification_setting.ParseTypeChannels(value); err != nil {
			return err
		}
	}
	if key == notification_setting.EmailShellOptionKey {
		if _, err := notification_setting.ParseEmailShell(value); err != nil {
			return err
		}
	}
	if key == notification_setting.OptionKey {
		if _, err := notification_setting.ParseOverrides(value); err != nil {
			return common.NewMessage(err.Error())
		}
	}
	if key == operation_setting.ToolPriceOptionKey {
		return operation_setting.ValidateToolPricesJSON(value)
	}
	if key == operation_setting.ChannelTestConcurrencyOptionKey {
		return operation_setting.ValidateChannelTestConcurrency(value)
	}
	if key == operation_setting.LogMaxRangeDaysOptionKey {
		return operation_setting.ValidateLogMaxRangeDays(value)
	}
	if key == "MaxTokenAutoGroups" {
		return setting.ValidateMaxTokenAutoGroups(value)
	}
	switch key {
	case "PlaygroundImageTTLDays":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxPlaygroundImageTTLDays {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxPlaygroundImageTTLDays, value)
		}
	case "PlaygroundImageMaxCountPerUser":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxPlaygroundImageMaxCount {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxPlaygroundImageMaxCount, value)
		}
	case "PlaygroundImageMaxTotalMBPerUser":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxPlaygroundImageMaxTotalMB {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxPlaygroundImageMaxTotalMB, value)
		}
	case "PlaygroundImageMaxPermanentPerUser":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxPlaygroundImageMaxPermanent {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxPlaygroundImageMaxPermanent, value)
		}
	case "UserSpaceInitialMB":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxUserSpaceInitialMB {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxUserSpaceInitialMB, value)
		}
	case "UserSpaceMaxPurchaseMB":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxUserSpaceMaxPurchaseMB {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxUserSpaceMaxPurchaseMB, value)
		}
	case "UserSpaceMaxPurchasedMB":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > setting.MaxUserSpaceMaxPurchasedMB {
			return fmt.Errorf("must be an integer in [0, %d], got %q", setting.MaxUserSpaceMaxPurchasedMB, value)
		}
	case "UserSpaceGlobalMaxMB":
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > setting.MaxUserSpaceGlobalMaxMB {
			return fmt.Errorf("must be an integer in (0, %d], got %q", setting.MaxUserSpaceGlobalMaxMB, value)
		}
	case "UserSpacePurchaseRatio":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil || f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) || f > setting.MaxUserSpacePurchaseRatio {
			return fmt.Errorf("must be a positive number in (0, %g], got %q", setting.MaxUserSpacePurchaseRatio, value)
		}
	case "GlassBlur":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 30 {
			return fmt.Errorf("must be an integer in [0, 30], got %q", value)
		}
	}
	return nil
}

func UpdateOption(key string, value string) error {
	if IsRequestPolicyOption(key) {
		return UpdateRequestPolicyOptions(map[string]string{key: value})
	}
	if IsPasskeyDomainOption(key) {
		_, err := UpdatePasskeyDomainOptions(map[string]string{key: value}, false, "")
		return err
	}
	if IsModelPricingOption(key) {
		return UpdateModelPricingOptions(map[string]string{key: value})
	}
	if err := validateOptionValue(key, value); err != nil {
		return err
	}
	// Save to database first
	option := Option{
		Key: key,
	}
	// https://gorm.io/docs/update.html#Save-All-Fields
	DB.FirstOrCreate(&option, Option{Key: key})
	option.Value = value
	// Save is a combination function.
	// If save value does not contain primary key, it will execute Create,
	// otherwise it will execute Update (with all fields).
	DB.Save(&option)
	// Update OptionMap
	return updateOptionMap(key, value)
}

// UpdateOptionsBulk persists multiple key/value pairs in a single database
// transaction, then dispatches them through updateOptionMap in one pass. If
// any DB write fails the whole transaction rolls back and no in-memory state
// is touched — safe for callers that must commit a set of related options
// atomically (e.g. payment gateway binding).
func UpdateOptionsBulk(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	for key := range values {
		if IsPasskeyDomainOption(key) {
			_, err := UpdatePasskeyDomainOptions(values, false, "")
			return err
		}
	}
	for key, value := range values {
		if err := validateOptionValue(key, value); err != nil {
			return err
		}
	}
	var policySnapshot *RequestPolicySnapshot
	for key := range values {
		if IsRequestPolicyOption(key) {
			requestPolicyOptionMutex.Lock()
			defer requestPolicyOptionMutex.Unlock()
			options := maps.Clone(CurrentRequestPolicy().Options)
			for key, value := range values {
				if IsRequestPolicyOption(key) {
					options[key] = value
				}
			}
			var err error
			policySnapshot, err = BuildRequestPolicy(options)
			if err != nil {
				return err
			}
			break
		}
	}

	err := DB.Transaction(func(tx *gorm.DB) error {
		for k, v := range values {
			option := Option{Key: k}
			if err := tx.FirstOrCreate(&option, Option{Key: k}).Error; err != nil {
				return err
			}
			option.Value = v
			if err := tx.Save(&option).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for k, v := range values {
		if err := updateOptionMap(k, v); err != nil {
			return err
		}
	}
	if policySnapshot != nil {
		requestPolicySnapshot.Store(policySnapshot)
	}
	return nil
}

func updateOptionMap(key string, value string) (err error) {
	if key == retiredThemeOptionKey || key == legacyAccessTokenRetireAtKey {
		common.OptionMapRWMutex.Lock()
		delete(common.OptionMap, key)
		common.OptionMapRWMutex.Unlock()
		return nil
	}
	common.OptionMapRWMutex.Lock()
	defer common.OptionMapRWMutex.Unlock()
	common.OptionMap[key] = value

	// 检查是否是模型配置 - 使用更规范的方式处理
	if handleConfigUpdate(key, value) {
		return nil // 已由配置系统处理
	}

	// 处理传统配置项...
	if strings.HasSuffix(key, "Permission") {
		intValue, _ := strconv.Atoi(value)
		switch key {
		case "FileUploadPermission":
			common.FileUploadPermission = intValue
		case "FileDownloadPermission":
			common.FileDownloadPermission = intValue
		case "ImageUploadPermission":
			common.ImageUploadPermission = intValue
		case "ImageDownloadPermission":
			common.ImageDownloadPermission = intValue
		}
	}
	// 两个后缀都要判:三个限流开关叫 CriticalRateLimitEnable / GlobalApiRateLimitEnable /
	// GlobalWebRateLimitEnable(结尾 "Enable"),其余布尔开关是 *Enabled(结尾 "Enabled",
	// 它不以 "Enable" 结尾——少一个 d 就是两批键)。只判 "Enabled" 会漏掉限流开关,
	// 于是设置页改了只写库、运行时永不生效。
	if strings.HasSuffix(key, "Enabled") || strings.HasSuffix(key, "Enable") || key == "DefaultCollapseSidebar" || key == "DefaultUseAutoGroup" || key == "SMTPForceAuthLogin" || key == "SMTPInsecureSkipVerify" {
		boolValue := value == "true"
		switch key {
		case "PasswordRegisterEnabled":
			common.PasswordRegisterEnabled = boolValue
		case "PasswordLoginEnabled":
			common.PasswordLoginEnabled = boolValue
		case "EmailVerificationEnabled":
			common.EmailVerificationEnabled = boolValue
		case "GitHubOAuthEnabled":
			common.GitHubOAuthEnabled = boolValue
		case "LinuxDOOAuthEnabled":
			common.LinuxDOOAuthEnabled = boolValue
		case "LinuxDoRefreshEnabled":
			common.LinuxDoRefreshEnabled = boolValue
		case "WeChatAuthEnabled":
			common.WeChatAuthEnabled = boolValue
		case "TelegramOAuthEnabled":
			common.TelegramOAuthEnabled = boolValue
		case "TurnstileCheckEnabled":
			common.TurnstileCheckEnabled = boolValue
		case "RegisterEnabled":
			common.RegisterEnabled = boolValue
		case "InviteCodeRegisterEnabled":
			common.InviteCodeRegisterEnabled = boolValue
		case "LoginChallengeEnabled":
			common.LoginChallengeEnabled = boolValue
		case "ActivationHoneypotEnabled":
			common.ActivationHoneypotEnabled = boolValue
		case "EmailDomainRestrictionEnabled":
			common.EmailDomainRestrictionEnabled = boolValue
		case "EmailAliasRestrictionEnabled":
			common.EmailAliasRestrictionEnabled = boolValue
		case "AutomaticDisableChannelEnabled":
			common.AutomaticDisableChannelEnabled = boolValue
		case "AutomaticEnableChannelEnabled":
			common.AutomaticEnableChannelEnabled = boolValue
		case "QuotaRemindEnabled":
			common.QuotaRemindEnabled = boolValue
		case "LogConsumeEnabled":
			common.LogConsumeEnabled = boolValue
		case "DisplayInCurrencyEnabled":
			// 兼容旧字段：同步到新配置 general_setting.quota_display_type（运行时生效）
			// true -> USD, false -> TOKENS
			newVal := "USD"
			if !boolValue {
				newVal = "TOKENS"
			}
			if cfg := config.GlobalConfig.Get("general_setting"); cfg != nil {
				_ = config.UpdateConfigFromMap(cfg, map[string]string{"quota_display_type": newVal})
			}
		case "DisplayTokenStatEnabled":
			common.DisplayTokenStatEnabled = boolValue
		case "DrawingEnabled":
			common.DrawingEnabled = boolValue
		case "TaskEnabled":
			common.TaskEnabled = boolValue
		case "TaskPluginEnabled":
			constant.TaskPluginEnabled = boolValue
			jsplugin.DefaultRegistry.SetEnabled(boolValue)
		case "DataExportEnabled":
			common.DataExportEnabled = boolValue
		case "DefaultCollapseSidebar":
			common.DefaultCollapseSidebar = boolValue
		case "MjNotifyEnabled":
			setting.MjNotifyEnabled = boolValue
		case "MjAccountFilterEnabled":
			setting.MjAccountFilterEnabled = boolValue
		case "MjModeClearEnabled":
			setting.MjModeClearEnabled = boolValue
		case "MjForwardUrlEnabled":
			setting.MjForwardUrlEnabled = boolValue
		case "MjActionCheckSuccessEnabled":
			setting.MjActionCheckSuccessEnabled = boolValue
		case "CheckSensitiveEnabled":
			setting.CheckSensitiveEnabled = boolValue
		case "DemoSiteEnabled":
			operation_setting.DemoSiteEnabled = boolValue
		case "SelfUseModeEnabled":
			operation_setting.SelfUseModeEnabled = boolValue
		case "UpdateCheckDevChannelEnabled":
			operation_setting.UpdateCheckDevChannelEnabled = boolValue
		case "AffiliateProgramEnabled":
			operation_setting.AffiliateProgramEnabled = boolValue
		case "CheckSensitiveOnPromptEnabled":
			setting.CheckSensitiveOnPromptEnabled = boolValue
		case "ModelRequestRateLimitEnabled":
			setting.ModelRequestRateLimitEnabled = boolValue
		case "StopOnSensitiveEnabled":
			setting.StopOnSensitiveEnabled = boolValue
		case "SMTPSSLEnabled":
			common.SMTPSSLEnabled = boolValue
		case "SMTPStartTLSEnabled":
			common.SMTPStartTLSEnabled = boolValue
		case "SMTPInsecureSkipVerify":
			common.SMTPInsecureSkipVerify = boolValue
		case "SMTPForceAuthLogin":
			common.SMTPForceAuthLogin = boolValue
		case "WorkerAllowHttpImageRequestEnabled":
			system_setting.WorkerAllowHttpImageRequestEnabled = boolValue
		case "DefaultUseAutoGroup":
			setting.DefaultUseAutoGroup = boolValue
		case "ExposeRatioEnabled":
			ratio_setting.SetExposeRatioEnabled(boolValue)
		case "SubscriptionAutoRenewEnabled":
			common.SubscriptionAutoRenewEnabled = boolValue
		case "SubscriptionPriorityEnabled":
			common.SubscriptionPriorityEnabled = boolValue
		case "SubscriptionGroupUpgradeEnabled":
			common.SubscriptionGroupUpgradeEnabled = boolValue
		case "SubscriptionExclusiveGroupEnabled":
			common.SubscriptionExclusiveGroupEnabled = boolValue
		case "CriticalRateLimitEnable":
			common.CriticalRateLimitEnable = boolValue
		case "GlobalApiRateLimitEnable":
			common.GlobalApiRateLimitEnable = boolValue
		case "GlobalWebRateLimitEnable":
			common.GlobalWebRateLimitEnable = boolValue
		}
	}
	if key == setting.TaskPluginDisabledFactoryKeysKey {
		jsplugin.DefaultRegistry.SetDisabledFactoryKeys(setting.ParseTaskPluginDisabledFactoryKeys(value))
	}
	switch key {
	case "InviteTrapGraceSeconds":
		common.InviteTrapGraceSeconds, _ = strconv.Atoi(value)
	case "PoWChallengeBits":
		// 人机校验难度（sha256 前导零位数）；0 = 关闭校验。
		common.ActivationPoWBits, _ = strconv.Atoi(value)
	case "EmailDomainWhitelist":
		common.EmailDomainWhitelist = strings.Split(value, ",")
	case "SMTPServer":
		common.SMTPServer = value
	case "MaxUserCount":
		common.MaxUserCount, _ = strconv.Atoi(value)
	case "SMTPPort":
		intValue, _ := strconv.Atoi(value)
		common.SMTPPort = intValue
	case "SMTPAccount":
		common.SMTPAccount = value
	case "SMTPFrom":
		common.SMTPFrom = value
	case "SMTPToken":
		common.SMTPToken = value
	case "ServerAddress":
		system_setting.ServerAddress = value
	case "TaskPublicAddress":
		system_setting.TaskPublicAddress = value
	case "WorkerUrl":
		system_setting.WorkerUrl = value
	case "WorkerValidKey":
		system_setting.WorkerValidKey = value
	case "PayAddress":
		operation_setting.PayAddress = value
	case "Chats":
		err = setting.UpdateChatsByJsonString(value)
	case "AutoGroups":
		err = setting.UpdateAutoGroupsByJsonString(value)
	case "MaxTokenAutoGroups":
		err = setting.UpdateMaxTokenAutoGroups(value)
	case "CustomCallbackAddress":
		operation_setting.CustomCallbackAddress = value
	case "EpayId":
		operation_setting.EpayId = value
	case "EpayKey":
		operation_setting.EpayKey = value
	case "Price":
		operation_setting.Price, _ = strconv.ParseFloat(value, 64)
	case "USDExchangeRate":
		operation_setting.USDExchangeRate, _ = strconv.ParseFloat(value, 64)
	case "MinTopUp":
		operation_setting.MinTopUp, _ = strconv.Atoi(value)
	case "TopupGroupRatio":
		err = common.UpdateTopupGroupRatioByJSONString(value)
	case "GitHubClientId":
		common.GitHubClientId = value
	case "GitHubClientSecret":
		common.GitHubClientSecret = value
	case "LinuxDOClientId":
		common.LinuxDOClientId = value
	case "LinuxDOClientSecret":
		common.LinuxDOClientSecret = value
	case "LinuxDOMinimumTrustLevel":
		common.LinuxDOMinimumTrustLevel, _ = strconv.Atoi(value)
	case "LinuxDoRefreshIntervalHours":
		common.LinuxDoRefreshIntervalHours, _ = strconv.Atoi(value)
	case "LinuxDOGroupMapping":
		err = common.UpdateLinuxDOGroupMappingByJSONString(value)
	case "LinuxDOBlacklist":
		common.SetLinuxDOBlacklist(value)
	case "Footer":
		common.Footer = value
	case "SystemName":
		common.SystemName = value
	case "Logo":
		common.Logo = value
	case "WeChatServerAddress":
		common.WeChatServerAddress = value
	case "WeChatServerToken":
		common.WeChatServerToken = value
	case "WeChatAccountQRCodeImageURL":
		common.WeChatAccountQRCodeImageURL = value
	case "TelegramBotToken":
		common.TelegramBotToken = value
	case "TelegramBotName":
		common.TelegramBotName = value
	case "TurnstileSiteKey":
		common.TurnstileSiteKey = value
	case "TurnstileSecretKey":
		common.TurnstileSecretKey = value
	case "QuotaForNewUser":
		common.QuotaForNewUser, _ = strconv.Atoi(value)
	case "QuotaForInviter":
		common.QuotaForInviter, _ = strconv.Atoi(value)
	case "QuotaForInvitee":
		common.QuotaForInvitee, _ = strconv.Atoi(value)
	case "DefaultUserGroup":
		common.DefaultUserGroup = strings.TrimSpace(value)
		if common.DefaultUserGroup == "" {
			common.DefaultUserGroup = "default"
		}
	case "UserPreferencePolicy":
		err = common.UpdateUserPreferencePolicyByJSONString(value)
	case notification_setting.OptionKey:
		err = notification_setting.SetOverridesFromJSONString(value)
	case notification_setting.ChannelsOptionKey:
		err = notification_setting.SetChannelStatesFromJSONString(value)
	case notification_setting.TypeChannelsOptionKey:
		err = notification_setting.SetTypeChannelsFromJSONString(value)
	case notification_setting.EmailShellOptionKey:
		err = notification_setting.SetEmailShellFromJSONString(value)
	case "QuotaRemindThreshold":
		common.QuotaRemindThreshold, _ = strconv.Atoi(value)
	case "PreConsumedQuota":
		common.PreConsumedQuota, _ = strconv.Atoi(value)
	case "SubscriptionMaxSimultaneous":
		common.SubscriptionMaxSimultaneous, _ = strconv.Atoi(value)
	case "ApiDomains":
		var domains []string
		if unmarshalErr := common.Unmarshal([]byte(value), &domains); unmarshalErr != nil {
			err = common.NewMessage("Invalid API domains format: {{error}}", map[string]any{"error": unmarshalErr.Error()})
		} else {
			common.ApiDomains = common.NormalizeApiDomains(domains)
		}
	case "ApiDomain":
		common.ApiDomain = common.NormalizeApiDomain(value)
	case "ApiDomainEnforce":
		common.ApiDomainEnforce, _ = strconv.ParseBool(value)
	case "CriticalRateLimitNum":
		common.CriticalRateLimitNum, _ = strconv.Atoi(value)
	case "CriticalRateLimitDuration":
		common.CriticalRateLimitDuration, _ = strconv.ParseInt(value, 10, 64)
	case "GlobalApiRateLimitNum":
		common.GlobalApiRateLimitNum, _ = strconv.Atoi(value)
	case "GlobalApiRateLimitDuration":
		common.GlobalApiRateLimitDuration, _ = strconv.ParseInt(value, 10, 64)
	case "GlobalWebRateLimitNum":
		common.GlobalWebRateLimitNum, _ = strconv.Atoi(value)
	case "GlobalWebRateLimitDuration":
		common.GlobalWebRateLimitDuration, _ = strconv.ParseInt(value, 10, 64)
	case "ModelRequestRateLimitCount":
		setting.ModelRequestRateLimitCount, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitDurationMinutes":
		setting.ModelRequestRateLimitDurationMinutes, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitSuccessCount":
		setting.ModelRequestRateLimitSuccessCount, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitGroup":
		err = setting.UpdateModelRequestRateLimitGroupByJSONString(value)
	case "RetryTimes":
		common.RetryTimes, _ = strconv.Atoi(value)
	case "ChannelCooldownEnabled":
		common.ChannelCooldownEnabled = value == "true"
	case "ChannelCooldownThreshold":
		common.ChannelCooldownThreshold, _ = strconv.Atoi(value)
	case "ChannelCooldownSeconds":
		common.ChannelCooldownSeconds, _ = strconv.Atoi(value)
	case "RateLimitRetryBackoffEnabled":
		common.RateLimitRetryBackoffEnabled = value == "true"
	case "RateLimitRetryBackoffBaseMS":
		common.RateLimitRetryBackoffBaseMS, _ = strconv.Atoi(value)
	case "RateLimitRetryBackoffMaxMS":
		common.RateLimitRetryBackoffMaxMS, _ = strconv.Atoi(value)
	case "RateLimitRetryBackoffJitterPct":
		common.RateLimitRetryBackoffJitterPct, _ = strconv.Atoi(value)
	case "DataExportInterval":
		common.DataExportInterval, _ = strconv.Atoi(value)
	case "DataExportDefaultTime":
		common.DataExportDefaultTime = value
	case "ModelRatio":
		err = ratio_setting.UpdateModelRatioByJSONString(value)
	case "GroupRatio":
		err = ratio_setting.UpdateGroupRatioByJSONString(value)
	case "SubscriptionGroupPriorities":
		err = SetSubscriptionGroupPrioritiesFromJSON(value)
	case "GroupGroupRatio":
		err = ratio_setting.UpdateGroupGroupRatioByJSONString(value)
	case "UserUsableGroups":
		err = setting.UpdateUserUsableGroupsByJSONString(value)
	case "GroupDescriptions":
		err = setting.UpdateGroupDescriptionsByJSONString(value)
	case "CompletionRatio":
		err = ratio_setting.UpdateCompletionRatioByJSONString(value)
	case "ModelPrice":
		err = ratio_setting.UpdateModelPriceByJSONString(value)
	case "CacheRatio":
		err = ratio_setting.UpdateCacheRatioByJSONString(value)
	case "CreateCacheRatio":
		err = ratio_setting.UpdateCreateCacheRatioByJSONString(value)
	case "ImageRatio":
		err = ratio_setting.UpdateImageRatioByJSONString(value)
	case "AudioRatio":
		err = ratio_setting.UpdateAudioRatioByJSONString(value)
	case "AudioCompletionRatio":
		err = ratio_setting.UpdateAudioCompletionRatioByJSONString(value)
	case "TopUpLink":
		common.TopUpLink = value
	//case "ChatLink":
	//	common.ChatLink = value
	//case "ChatLink2":
	//	common.ChatLink2 = value
	case "ChannelDisableThreshold":
		common.ChannelDisableThreshold, _ = strconv.ParseFloat(value, 64)
	case "QuotaPerUnit":
		common.QuotaPerUnit, _ = strconv.ParseFloat(value, 64)
	case "SensitiveWords":
		setting.SensitiveWordsFromString(value)
	case "AutomaticDisableKeywords":
		operation_setting.AutomaticDisableKeywordsFromString(value)
	case "AutomaticDisableStatusCodes":
		err = operation_setting.AutomaticDisableStatusCodesFromString(value)
	case "AutomaticRetryStatusCodes":
		err = operation_setting.AutomaticRetryStatusCodesFromString(value)
	case "StreamCacheQueueLength":
		setting.StreamCacheQueueLength, _ = strconv.Atoi(value)
	case "PlaygroundImageTTLDays":
		day, _ := strconv.Atoi(value)
		if day < 1 {
			day = setting.DefaultPlaygroundImageTTLDays
		}
		setting.PlaygroundImageTTLDays = day
	case "PlaygroundImageMaxCountPerUser":
		n, _ := strconv.Atoi(value)
		if n < 1 {
			n = setting.DefaultPlaygroundImageMaxCountPerUser
		}
		setting.PlaygroundImageMaxCountPerUser = n
	case "PlaygroundImageMaxTotalMBPerUser":
		mb, _ := strconv.Atoi(value)
		if mb < 1 {
			mb = setting.DefaultPlaygroundImageMaxTotalMBPerUser
		}
		setting.PlaygroundImageMaxTotalBytesPerUser = mb << 20
	case "PlaygroundImageMaxPermanentPerUser":
		n, _ := strconv.Atoi(value)
		if n < 1 {
			n = setting.DefaultPlaygroundImageMaxPermanentPerUser
		}
		setting.PlaygroundImageMaxPermanentPerUser = n
	case "UserSpaceInitialMB":
		mb, _ := strconv.Atoi(value)
		if mb < 1 {
			mb = setting.DefaultUserSpaceInitialMB
		}
		setting.UserSpaceInitialMB = mb
	case "UserSpacePurchaseRatio":
		f, _ := strconv.ParseFloat(value, 64)
		if f <= 0 {
			f = setting.DefaultUserSpacePurchaseRatio
		}
		setting.UserSpacePurchaseRatio = f
	case "UserSpaceMaxPurchaseMB":
		mb, _ := strconv.Atoi(value)
		if mb < 1 {
			mb = setting.DefaultUserSpaceMaxPurchaseMB
		}
		setting.UserSpaceMaxPurchaseMB = mb
	case "UserSpaceMaxPurchasedMB":
		mb, _ := strconv.Atoi(value)
		if mb < 0 {
			mb = setting.DefaultUserSpaceMaxPurchasedMB
		}
		setting.UserSpaceMaxPurchasedMB = mb
	case "UserSpaceGlobalMaxMB":
		mb, _ := strconv.Atoi(value)
		if mb < 1 {
			mb = setting.DefaultUserSpaceGlobalMaxMB
		}
		setting.UserSpaceGlobalMaxMB = mb
	case "PayMethods":
		err = operation_setting.UpdatePayMethodsByJsonString(value)
	}
	return err
}

// handleConfigUpdate 处理分层配置更新，返回是否已处理
func handleConfigUpdate(key, value string) bool {
	if key == operation_setting.ToolPriceOptionKey {
		operation_setting.LoadToolPricesFromJSONString(value)
		return true
	}

	parts := strings.SplitN(key, ".", 2)
	if len(parts) != 2 {
		return false // 不是分层配置
	}

	configName := parts[0]
	configKey := parts[1]

	// 获取配置对象
	cfg := config.GlobalConfig.Get(configName)
	if cfg == nil {
		return false // 未注册的配置
	}

	// 更新配置
	configMap := map[string]string{
		configKey: value,
	}
	config.UpdateConfigFromMap(cfg, configMap)

	// 特定配置的后处理
	if configName == "performance_setting" {
		performance_setting.UpdateAndSync()
	} else if configName == "billing_setting" {
		InvalidatePricingCache()
		ratio_setting.InvalidateExposedDataCache()
	}

	return true // 已处理
}

// EnsureEmailProvidersMaterialized 把站点级的老邮件配置（EmailProvider / ResendApiKey /
// ResendFrom / SMTP*）落成通道清单里的条目，只在清单还是空的时候做一次。
// 不做的话设置页按清单渲染什么都看不到，而发信其实仍在吃老选项 —— 两边对不上就是坑。
func EnsureEmailProvidersMaterialized() {
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[common.EmailProvidersOptionKey])
	common.OptionMapRWMutex.RUnlock()
	if raw != "" {
		// 清单已存在：只补「一条都没在用」这种状态
		entries, err := common.ParseEmailProviders(raw)
		if err != nil {
			return
		}
		normalized, changed := common.NormalizeEmailProviders(entries)
		if !changed {
			return
		}
		data, err := common.MarshalEmailProviders(normalized)
		if err != nil {
			common.SysError("补齐邮件通道状态失败: " + err.Error())
			return
		}
		if err := UpdateOption(common.EmailProvidersOptionKey, data); err != nil {
			common.SysError("写入邮件通道清单失败: " + err.Error())
			return
		}
		common.SysLog("邮件通道清单里没有一条在用，已把第一条已配置的设为在用")
		return
	}
	entries := common.MaterializableEmailProviders()
	if len(entries) == 0 {
		return
	}
	data, err := json.Marshal(entries)
	if err != nil {
		common.SysError("整理邮件通道失败: " + err.Error())
		return
	}
	if err := UpdateOption(common.EmailProvidersOptionKey, string(data)); err != nil {
		common.SysError("写入邮件通道清单失败: " + err.Error())
		return
	}
	common.SysLog("已将既有邮件配置整理为通道清单，共 " + strconv.Itoa(len(entries)) + " 条")
}
