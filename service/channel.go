package service

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

func formatNotifyType(channelId int, status int) string {
	return fmt.Sprintf("%s_%d_%d", dto.NotifyTypeChannelUpdate, channelId, status)
}

func shouldCloseActiveWebSocketsAfterDisable(channelId int) bool {
	channel, err := model.GetChannelById(channelId, true)
	if err != nil {
		common.SysLog(common.LogText("failed to check channel status before closing active websockets: channel_id=%d, error=%v", channelId, err))
		return true
	}
	return channel.Status != common.ChannelStatusEnabled
}

// disable & notify
func DisableChannel(channelError types.ChannelError, reason string) {
	common.SysLog(common.LogText("channel %q (#%d) failed, disabling it, reason: %s", channelError.ChannelName, channelError.ChannelId, common.LocalLogPreview(reason)))

	// 检查是否启用自动禁用功能
	if !channelError.AutoBan {
		common.SysLog(common.LogText("channel %q (#%d) has automatic disabling turned off, skipping", channelError.ChannelName, channelError.ChannelId))
		return
	}

	success := model.UpdateChannelStatus(channelError.ChannelId, channelError.UsingKey, common.ChannelStatusAutoDisabled, reason)
	if success {
		if shouldCloseActiveWebSocketsAfterDisable(channelError.ChannelId) {
			CloseActiveWebSocketsForChannel(channelError.ChannelId, ChannelDisabledCloseReason)
		}
		params := map[string]any{"Name": channelError.ChannelName, "Id": channelError.ChannelId, "Reason": reason}
		NotifyChannelWatchers(formatNotifyType(channelError.ChannelId, common.ChannelStatusAutoDisabled), map[string]string{
			"name": channelError.ChannelName, "id": fmt.Sprintf("%d", channelError.ChannelId), "reason": reason,
		}, func(lang string) (string, string) {
			return i18n.Translate(lang, i18n.MsgChannelNotifyDisabledSubject, params), i18n.Translate(lang, i18n.MsgChannelNotifyDisabledContent, params)
		})
	}
}

func EnableChannel(channelId int, usingKey string, channelName string) {
	// 还有自动化来源按着它时不要点亮：那是别人（账户余量 / 模型规则）的停用理由，
	// 测活成功只能证明"请求通得了"，证明不了"该放行"。
	if channel, err := model.GetChannelById(channelId, false); err == nil && channel != nil {
		if len(channel.ChannelDisableSources()) > 0 {
			common.SysLog(common.LogText("channel %q (#%d) still holds automatic disable sources, skip auto enable", channelName, channelId))
			return
		}
	}
	success := model.UpdateChannelStatus(channelId, usingKey, common.ChannelStatusEnabled, "")
	if success {
		params := map[string]any{"Name": channelName, "Id": channelId}
		NotifyChannelWatchers(formatNotifyType(channelId, common.ChannelStatusEnabled), map[string]string{
			"name": channelName, "id": fmt.Sprintf("%d", channelId), "reason": "",
		}, func(lang string) (string, string) {
			return i18n.Translate(lang, i18n.MsgChannelNotifyEnabledSubject, params), i18n.Translate(lang, i18n.MsgChannelNotifyEnabledContent, params)
		})
	}
}

// ShouldDisableByRule 按账户自己配的规则判断要不要停用。
// 状态码必填；错误信息可选 —— 填了就要求同时命中（状态码 + 关键词之一），
// 没填就只看状态码。规则是运营自己下的意图，配了哪几项就按哪几项判。
func ShouldDisableByRule(statusCodes string, keywords string, err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	statusCodes = strings.TrimSpace(statusCodes)
	if statusCodes == "" {
		return false
	}
	keywords = strings.TrimSpace(keywords)
	matchedCode := false
	for _, r := range ParseChannelRetryRanges(statusCodes) {
		if err.StatusCode >= r.Start && err.StatusCode <= r.End {
			matchedCode = true
			break
		}
	}
	if !matchedCode {
		return false
	}
	if keywords == "" {
		// 没配关键词：状态码命中即停用。
		return true
	}
	message := strings.ToLower(err.Error())
	for _, keyword := range strings.Split(keywords, "\n") {
		keyword = strings.TrimSpace(strings.ToLower(keyword))
		if keyword != "" && strings.Contains(message, keyword) {
			return true
		}
	}
	return false
}

func ShouldDisableChannel(err *types.NewAPIError) bool {
	if !common.AutomaticDisableChannelEnabled {
		return false
	}
	if err == nil {
		return false
	}
	if types.IsChannelError(err) {
		return true
	}
	if types.IsSkipRetryError(err) {
		return false
	}
	if operation_setting.ShouldDisableByStatusCode(err.StatusCode) {
		return true
	}

	lowerMessage := strings.ToLower(err.Error())
	search, _ := AcSearch(lowerMessage, operation_setting.AutomaticDisableKeywords, true)
	return search
}

func ShouldEnableChannel(newAPIError *types.NewAPIError, status int) bool {
	if !common.AutomaticEnableChannelEnabled {
		return false
	}
	if newAPIError != nil {
		return false
	}
	if status != common.ChannelStatusAutoDisabled {
		return false
	}
	return true
}
