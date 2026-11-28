// @muw-owned
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"github.com/smartwalle/alipay/v3"
)

// ErrAlipayNotConfigured 站点还没有可用的支付宝配置。
var ErrAlipayNotConfigured = errors.New("alipay is not configured")

var alipayClientCache struct {
	mu          sync.Mutex
	fingerprint string
	client      *alipay.Client
}

// normalizeAlipayKeyMaterial 兼容三种常见贴法：带 PEM 头、裸 base64、用字面量 \n 折行。
func normalizeAlipayKeyMaterial(raw string) string {
	value := strings.TrimSpace(strings.ReplaceAll(raw, `\n`, "\n"))
	if value == "" || strings.HasPrefix(value, "-") {
		return value
	}
	return strings.Join(strings.Fields(value), "")
}

func alipayFingerprint(setting *operation_setting.AlipaySetting) string {
	digest := sha256.New()
	for _, part := range []string{
		setting.AppId,
		setting.PrivateKey,
		setting.AlipayPublicKey,
		setting.AppCertPublicKey,
		setting.AlipayCertPublicKey,
		setting.AlipayRootCert,
	} {
		digest.Write([]byte(part))
		digest.Write([]byte{0})
	}
	if setting.Sandbox {
		digest.Write([]byte("sandbox"))
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// GetAlipayClient 按当前配置返回客户端；配置变了自动重建。
func GetAlipayClient() (*alipay.Client, error) {
	setting := operation_setting.GetAlipaySetting()
	if !setting.IsConfigured() {
		return nil, ErrAlipayNotConfigured
	}
	fingerprint := alipayFingerprint(setting)
	alipayClientCache.mu.Lock()
	defer alipayClientCache.mu.Unlock()
	if alipayClientCache.client != nil && alipayClientCache.fingerprint == fingerprint {
		return alipayClientCache.client, nil
	}
	client, err := alipay.New(strings.TrimSpace(setting.AppId), normalizeAlipayKeyMaterial(setting.PrivateKey), !setting.Sandbox)
	if err != nil {
		return nil, err
	}
	if setting.UsesCertMode() {
		if err = client.LoadAppCertPublicKey(normalizeAlipayKeyMaterial(setting.AppCertPublicKey)); err != nil {
			return nil, err
		}
		if err = client.LoadAlipayCertPublicKey(normalizeAlipayKeyMaterial(setting.AlipayCertPublicKey)); err != nil {
			return nil, err
		}
		if err = client.LoadAliPayRootCert(normalizeAlipayKeyMaterial(setting.AlipayRootCert)); err != nil {
			return nil, err
		}
	} else if err = client.LoadAliPayPublicKey(normalizeAlipayKeyMaterial(setting.AlipayPublicKey)); err != nil {
		return nil, err
	}
	alipayClientCache.client = client
	alipayClientCache.fingerprint = fingerprint
	return client, nil
}

// InvalidateAlipayClient 配置变更后丢弃已缓存的客户端。
func InvalidateAlipayClient() {
	alipayClientCache.mu.Lock()
	alipayClientCache.client = nil
	alipayClientCache.fingerprint = ""
	alipayClientCache.mu.Unlock()
}

func alipayTimeoutExpress() string {
	if express := strings.TrimSpace(operation_setting.GetAlipaySetting().TimeoutExpress); express != "" {
		return express
	}
	return "30m"
}

// AlipayTimeoutSeconds 把 timeout_express 折算成秒，供前端倒计时。
// 支付宝口径是「数字 + m/h/d/c」；解析不了（或没配）时按默认 30 分钟。
func AlipayTimeoutSeconds() int {
	express := strings.ToLower(alipayTimeoutExpress())
	if len(express) < 2 {
		return 1800
	}
	value, err := strconv.Atoi(express[:len(express)-1])
	if err != nil || value <= 0 {
		return 1800
	}
	unit := express[len(express)-1]
	switch unit {
	case 'm':
		return value * 60
	case 'h':
		return value * 3600
	case 'd':
		return value * 86400
	case 'c':
		// 官方口径里 1c 表示「当天 0 点关闭」（不是 24 小时），这里按截止到次日 0 点折算。
		now := time.Now()
		midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, value)
		return int(time.Until(midnight).Seconds())
	default:
		return 1800
	}
}

// AlipayPagePayURL 电脑网站支付 / 手机网站支付的下单跳转地址。
func AlipayPagePayURL(tradeNo, subject string, amount decimal.Decimal, notifyURL, returnURL string, mobile bool) (string, error) {
	client, err := GetAlipayClient()
	if err != nil {
		return "", err
	}
	trade := alipay.Trade{
		NotifyURL:      notifyURL,
		ReturnURL:      returnURL,
		Subject:        subject,
		OutTradeNo:     tradeNo,
		TotalAmount:    amount.StringFixed(2),
		TimeoutExpress: alipayTimeoutExpress(),
	}
	var payURL *url.URL
	if mobile {
		trade.ProductCode = "QUICK_WAP_WAY"
		payURL, err = client.TradeWapPay(alipay.TradeWapPay{Trade: trade})
	} else {
		trade.ProductCode = "FAST_INSTANT_TRADE_PAY"
		payURL, err = client.TradePagePay(alipay.TradePagePay{Trade: trade})
	}
	if err != nil {
		return "", err
	}
	return payURL.String(), nil
}

// AlipayPrecreate 当面付预下单，返回二维码码串。
func AlipayPrecreate(ctx context.Context, tradeNo, subject string, amount decimal.Decimal, notifyURL string) (string, error) {
	client, err := GetAlipayClient()
	if err != nil {
		return "", err
	}
	rsp, err := client.TradePreCreate(ctx, alipay.TradePreCreate{
		Trade: alipay.Trade{
			NotifyURL:      notifyURL,
			Subject:        subject,
			OutTradeNo:     tradeNo,
			TotalAmount:    amount.StringFixed(2),
			ProductCode:    "FACE_TO_FACE_PAYMENT",
			TimeoutExpress: alipayTimeoutExpress(),
		},
	})
	if err != nil {
		return "", err
	}
	if !rsp.IsSuccess() {
		return "", rsp.Error
	}
	if strings.TrimSpace(rsp.QRCode) == "" {
		return "", errors.New("alipay precreate returned an empty qr_code")
	}
	return rsp.QRCode, nil
}

// VerifyAlipayNotification 校验异步通知签名并解析出交易信息。
func VerifyAlipayNotification(ctx context.Context, values url.Values) (*alipay.Notification, error) {
	client, err := GetAlipayClient()
	if err != nil {
		return nil, err
	}
	return client.DecodeNotification(ctx, values)
}
