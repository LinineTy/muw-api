// @muw-owned
package operation_setting

import "strings"

const (
	// PayProviderEpay 易支付协议网关；老配置没有 provider 字段时按它处理。
	PayProviderEpay = "epay"
	// PayProviderAlipay 支付宝官方直连接口。
	PayProviderAlipay = "alipay"
)

// PayMethodProvider 读出支付方式归属的网关实现。
func PayMethodProvider(method map[string]string) string {
	if provider := strings.ToLower(strings.TrimSpace(method["provider"])); provider != "" {
		return provider
	}
	return PayProviderEpay
}

// GetPayMethodByType 按 type 找支付方式配置。
func GetPayMethodByType(methodType string) (map[string]string, bool) {
	for _, method := range PayMethods {
		if method["type"] == methodType {
			return method, true
		}
	}
	return nil, false
}
