// @muw-owned
package operation_setting

import (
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
