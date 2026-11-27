package controller

import (
	"strings"

	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// isEpayTopUpEnabled 在线充值开关：易支付网关或支付宝直连任一可用即算开启。
func isEpayTopUpEnabled() bool {
	if len(operation_setting.PayMethods) == 0 {
		return false
	}
	if isEpayWebhookConfigured() {
		return true
	}
	return hasAlipayPayMethod() && operation_setting.GetAlipaySetting().IsConfigured()
}

func hasAlipayPayMethod() bool {
	for _, method := range operation_setting.PayMethods {
		if operation_setting.PayMethodProvider(method) == operation_setting.PayProviderAlipay {
			return true
		}
	}
	return false
}

func isEpayWebhookConfigured() bool {
	return strings.TrimSpace(operation_setting.PayAddress) != "" &&
		strings.TrimSpace(operation_setting.EpayId) != "" &&
		strings.TrimSpace(operation_setting.EpayKey) != ""
}

func isEpayWebhookEnabled() bool {
	return isEpayTopUpEnabled()
}
