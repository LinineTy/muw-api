// @muw-owned
package operation_setting

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// AlipaySetting 支付宝官方直连（电脑网站支付 / 手机网站支付 / 当面付扫码）的站点级配置。
// 选项键形如 alipay_setting.app_id，走分层配置注册后落 options 表。
// 证书模式与普通公钥模式二选一：三张证书都填则用证书模式，否则用支付宝公钥。
type AlipaySetting struct {
	Enabled             bool   `json:"enabled"`
	Sandbox             bool   `json:"sandbox"`
	AppId               string `json:"app_id"`
	PrivateKey          string `json:"private_key"`
	AlipayPublicKey     string `json:"alipay_public_key"`
	AppCertPublicKey    string `json:"app_cert_public_key"`
	AlipayCertPublicKey string `json:"alipay_cert_public_key"`
	AlipayRootCert      string `json:"alipay_root_cert"`
	SellerId            string `json:"seller_id"`
	Subject             string `json:"subject"`
	TimeoutExpress      string `json:"timeout_express"`
}

var alipaySetting = AlipaySetting{
	Enabled:        false,
	Sandbox:        false,
	TimeoutExpress: "30m",
}

func init() {
	config.GlobalConfig.Register("alipay_setting", &alipaySetting)
}

func GetAlipaySetting() *AlipaySetting {
	return &alipaySetting
}

// UsesCertMode 三张证书齐全才走证书模式。
func (s *AlipaySetting) UsesCertMode() bool {
	return strings.TrimSpace(s.AppCertPublicKey) != "" &&
		strings.TrimSpace(s.AlipayCertPublicKey) != "" &&
		strings.TrimSpace(s.AlipayRootCert) != ""
}

// IsConfigured 判断是否具备发起支付的最小配置。
func (s *AlipaySetting) IsConfigured() bool {
	if !s.Enabled || strings.TrimSpace(s.AppId) == "" || strings.TrimSpace(s.PrivateKey) == "" {
		return false
	}
	return s.UsesCertMode() || strings.TrimSpace(s.AlipayPublicKey) != ""
}

// OrderSubject 订单标题；未配置时用站点名兜底。
func (s *AlipaySetting) OrderSubject(fallback string) string {
	if subject := strings.TrimSpace(s.Subject); subject != "" {
		return subject
	}
	return fallback
}

// AlipayOptionPrefix 批量保存放开的选项前缀：支付宝直连的整组密钥必须同时生效。
const AlipayOptionPrefix = "alipay_setting."

// AlipayPrivateKeyOptionKey 私钥只写不读，设置接口不会把它返回给页面。
const AlipayPrivateKeyOptionKey = AlipayOptionPrefix + "private_key"

// IsBulkUpdatableKey 批量保存只放开支付宝直连这一组配置；
// 其它键走单条保存，才能带上各自的校验与副作用。
func IsBulkUpdatableKey(key string) bool {
	return strings.HasPrefix(key, AlipayOptionPrefix)
}

// timeoutExpressPattern 支付宝 timeout_express 的口径：数字 + m/h/d/c。
var timeoutExpressPattern = regexp.MustCompile(`(?i)^[1-9][0-9]*[mhdc]$`)

// ValidateBulkUpdate 校验一批支付宝配置：键名、布尔值、超时写法，
// 并把改动合并到当前配置后判断能否启用，避免只写进去半套密钥就打开开关。
func ValidateBulkUpdate(values map[string]string) error {
	merged := *GetAlipaySetting()
	for key, value := range values {
		if !IsBulkUpdatableKey(key) {
			return fmt.Errorf("option %s is not an Alipay setting", key)
		}
		name := strings.TrimPrefix(key, AlipayOptionPrefix)
		switch name {
		case "enabled", "sandbox":
			parsed, err := strconv.ParseBool(strings.TrimSpace(value))
			if err != nil {
				return fmt.Errorf("%s must be true or false", key)
			}
			if name == "enabled" {
				merged.Enabled = parsed
			} else {
				merged.Sandbox = parsed
			}
		case "app_id":
			merged.AppId = strings.TrimSpace(value)
		case "private_key":
			merged.PrivateKey = value
		case "alipay_public_key":
			merged.AlipayPublicKey = value
		case "app_cert_public_key":
			merged.AppCertPublicKey = value
		case "alipay_cert_public_key":
			merged.AlipayCertPublicKey = value
		case "alipay_root_cert":
			merged.AlipayRootCert = value
		case "seller_id":
			merged.SellerId = strings.TrimSpace(value)
		case "subject":
			merged.Subject = strings.TrimSpace(value)
		case "timeout_express":
			trimmed := strings.TrimSpace(value)
			if trimmed != "" && !timeoutExpressPattern.MatchString(trimmed) {
				return fmt.Errorf("timeout_express must look like 30m, 1h or 1c")
			}
			merged.TimeoutExpress = trimmed
		default:
			return fmt.Errorf("option %s is not an Alipay setting", key)
		}
	}
	if merged.Enabled && !merged.IsConfigured() {
		return fmt.Errorf("Alipay direct payment needs the app ID, the app private key and either the Alipay public key or all three certificates before it can be enabled")
	}
	return nil
}
