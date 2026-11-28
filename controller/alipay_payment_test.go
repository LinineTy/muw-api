// @muw-owned
package controller

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func alipayTestKeyPair(t *testing.T) (privateKeyPEM, publicKeyPEM string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	privateKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER}))
	publicKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	return privateKeyPEM, publicKeyPEM
}

// setupAlipayTestEnv 建一套单连接的 SQLite 库，并把支付宝配置指向测试密钥对。
func setupAlipayTestEnv(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	privateKey, publicKey := alipayTestKeyPair(t)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.TopUp{}, &model.Log{}))

	previousDB, previousLogDB := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	previousRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	// updateOptionMap 会写 OptionMap，测试进程里它默认是 nil。
	previousOptionMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.RedisEnabled = previousRedisEnabled
		common.OptionMap = previousOptionMap
	})

	setting := operation_setting.GetAlipaySetting()
	snapshot := *setting
	t.Cleanup(func() {
		*setting = snapshot
		service.InvalidateAlipayClient()
	})
	setting.Enabled = true
	setting.Sandbox = true
	setting.AppId = "2026000000000000"
	setting.PrivateKey = privateKey
	setting.AlipayPublicKey = publicKey
	setting.AppCertPublicKey = ""
	setting.AlipayCertPublicKey = ""
	setting.AlipayRootCert = ""
	setting.SellerId = "2088000000000000"
	setting.Subject = "Test top-up"
	service.InvalidateAlipayClient()
	return db
}

// signAlipayForm 用应用私钥照支付宝的验签口径对通知参数签名。
func signAlipayForm(t *testing.T, form url.Values) url.Values {
	t.Helper()
	client, err := service.GetAlipayClient()
	require.NoError(t, err)
	signature, err := client.SignValues(form)
	require.NoError(t, err)
	signed := url.Values{}
	for key, values := range form {
		signed[key] = values
	}
	signed.Set("sign", base64.StdEncoding.EncodeToString(signature))
	signed.Set("sign_type", "RSA2")
	return signed
}

func newAlipayNotifyForm(tradeNo string, money string) url.Values {
	return url.Values{
		"app_id":       {"2026000000000000"},
		"charset":      {"utf-8"},
		"notify_time":  {"2026-11-28 01:00:00"},
		"notify_type":  {"trade_status_sync"},
		"notify_id":    {"test-notify-id"},
		"out_trade_no": {tradeNo},
		"trade_no":     {"2026112822001400000000000001"},
		"trade_status": {"TRADE_SUCCESS"},
		"total_amount": {money},
		"seller_id":    {"2088000000000000"},
		"version":      {"1.0"},
	}
}

func postAlipayNotify(t *testing.T, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	body := form.Encode()
	request := httptest.NewRequest(http.MethodPost, "/api/user/alipay/notify", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = request
	AlipayNotify(ctx)
	return recorder
}

func createAlipayTestUser(t *testing.T, quota int) *model.User {
	t.Helper()
	user := &model.User{
		Username: "alipay-test-user",
		Password: "password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
		Quota:    quota,
	}
	require.NoError(t, model.DB.Create(user).Error)
	return user
}

func createAlipayTestOrder(t *testing.T, userId int, tradeNo string, money float64, provider string) {
	t.Helper()
	order := &model.TopUp{
		UserId:          userId,
		Amount:          1,
		Money:           money,
		TradeNo:         tradeNo,
		PaymentMethod:   "alipay",
		PaymentProvider: provider,
		CreateTime:      common.GetTimestamp(),
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, order.Insert())
}

// 正常回调：验签通过、金额一致 ⇒ 回 success 并把额度记到账上。
func TestAlipayNotifyCreditsMatchingOrder(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR1NOabc123", 1.00, model.PaymentProviderAlipay)

	recorder := postAlipayNotify(t, signAlipayForm(t, newAlipayNotifyForm("USR1NOabc123", "1.00")))
	require.Equal(t, "success", recorder.Body.String())

	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, int(common.QuotaPerUnit), reloaded.Quota)

	order := model.GetTopUpByTradeNo("USR1NOabc123")
	require.NotNil(t, order)
	require.Equal(t, common.TopUpStatusSuccess, order.Status)
}

// 金额被改小：验签能过但金额比对不上 ⇒ 不记账，回 fail 让支付宝重试。
func TestAlipayNotifyRejectsAmountMismatch(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR2NOabc124", 10.00, model.PaymentProviderAlipay)

	recorder := postAlipayNotify(t, signAlipayForm(t, newAlipayNotifyForm("USR2NOabc124", "0.01")))
	require.Equal(t, "fail", recorder.Body.String())

	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, 0, reloaded.Quota)
	require.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo("USR2NOabc124").Status)
}

// 签名被篡改：直接拒绝，不碰数据库。
func TestAlipayNotifyRejectsTamperedSignature(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR3NOabc125", 1.00, model.PaymentProviderAlipay)

	form := signAlipayForm(t, newAlipayNotifyForm("USR3NOabc125", "1.00"))
	form.Set("total_amount", "999.00")
	recorder := postAlipayNotify(t, form)
	require.Equal(t, "fail", recorder.Body.String())

	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, 0, reloaded.Quota)
}

// 易支付订单收到支付宝回调：provider 不匹配，不能串单。
func TestAlipayNotifyRejectsForeignProvider(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR4NOabc126", 1.00, model.PaymentProviderEpay)

	recorder := postAlipayNotify(t, signAlipayForm(t, newAlipayNotifyForm("USR4NOabc126", "1.00")))
	require.Equal(t, "fail", recorder.Body.String())

	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, 0, reloaded.Quota)
}

// 商户号对不上的通知一律拒绝。
func TestAlipayNotifyRejectsAppIdMismatch(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR5NOabc127", 1.00, model.PaymentProviderAlipay)

	form := newAlipayNotifyForm("USR5NOabc127", "1.00")
	form.Set("app_id", "2026999999999999")
	recorder := postAlipayNotify(t, signAlipayForm(t, form))
	require.Equal(t, "fail", recorder.Body.String())
}

// 支付方式的网关归属：新字段优先，老配置没有 provider 时按易支付处理。
func TestPayMethodProviderResolution(t *testing.T) {
	require.Equal(t, operation_setting.PayProviderEpay, operation_setting.PayMethodProvider(map[string]string{"type": "alipay"}))
	require.Equal(t, operation_setting.PayProviderAlipay, operation_setting.PayMethodProvider(map[string]string{"type": "alipay", "provider": "alipay"}))
	require.Equal(t, operation_setting.PayProviderEpay, operation_setting.PayMethodProvider(map[string]string{"type": "epay", "provider": ""}))
}

// 没配置支付宝时下单要被挡在落库之前：返回配置提示，且不留下 pending 订单。
func TestRequestAlipayPaymentRejectsUnconfiguredGateway(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)

	setting := operation_setting.GetAlipaySetting()
	setting.Enabled = false
	service.InvalidateAlipayClient()

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", user.Id)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/pay", strings.NewReader(`{}`))
	requestAlipayPayment(ctx, EpayRequest{Amount: 10, PaymentMethod: "alipay"}, 10, map[string]string{"type": "alipay", "provider": "alipay"})

	require.Contains(t, recorder.Body.String(), "not been configured")
	var count int64
	require.NoError(t, model.DB.Model(&model.TopUp{}).Count(&count).Error)
	require.Zero(t, count)
}

// 关闭通知：待支付订单收尾成失败，不再一直挂着。
func TestAlipayNotifyClosedMarksPendingOrderFailed(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR6NOabc128", 1.00, model.PaymentProviderAlipay)

	form := newAlipayNotifyForm("USR6NOabc128", "1.00")
	form.Set("trade_status", "TRADE_CLOSED")
	recorder := postAlipayNotify(t, signAlipayForm(t, form))
	require.Equal(t, "success", recorder.Body.String())

	require.Equal(t, common.TopUpStatusFailed, model.GetTopUpByTradeNo("USR6NOabc128").Status)
	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, 0, reloaded.Quota)
}

// 已成功的单收到关闭通知（付款后全额退款）：状态与额度都不能被改写，但仍回 success 停止重试。
func TestAlipayNotifyClosedLeavesSettledOrder(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)
	createAlipayTestOrder(t, user.Id, "USR7NOabc129", 1.00, model.PaymentProviderAlipay)

	paid := signAlipayForm(t, newAlipayNotifyForm("USR7NOabc129", "1.00"))
	require.Equal(t, "success", postAlipayNotify(t, paid).Body.String())

	closed := newAlipayNotifyForm("USR7NOabc129", "1.00")
	closed.Set("trade_status", "TRADE_CLOSED")
	require.Equal(t, "success", postAlipayNotify(t, signAlipayForm(t, closed)).Body.String())

	require.Equal(t, common.TopUpStatusSuccess, model.GetTopUpByTradeNo("USR7NOabc129").Status)
	reloaded, err := model.GetUserById(user.Id, false)
	require.NoError(t, err)
	require.Equal(t, int(common.QuotaPerUnit), reloaded.Quota)
}

// 未知网关不能被静默当成易支付下单。
func TestRequestEpayRejectsUnknownProvider(t *testing.T) {
	setupAlipayTestEnv(t)
	user := createAlipayTestUser(t, 0)

	previousMethods := operation_setting.PayMethods
	operation_setting.PayMethods = []map[string]string{
		{"type": "wechat", "name": "WeChat", "provider": "wechatpay"},
	}
	t.Cleanup(func() { operation_setting.PayMethods = previousMethods })

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", user.Id)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/pay", strings.NewReader(`{"amount":10,"payment_method":"wechat"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	RequestEpay(ctx)

	require.Contains(t, recorder.Body.String(), "misconfigured")
	var count int64
	require.NoError(t, model.DB.Model(&model.TopUp{}).Count(&count).Error)
	require.Zero(t, count)
}

// 批量保存：一次请求写入整组配置，并立即热更新到运行时。
func TestUpdateOptionsBulkSavesAndAppliesAll(t *testing.T) {
	setupAlipayTestEnv(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Option{}))
	setting := operation_setting.GetAlipaySetting()
	setting.AppId = ""
	setting.Enabled = false

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/api/option/bulk", strings.NewReader(
		`{"options":[{"key":"alipay_setting.app_id","value":"2026000000000001"},{"key":"alipay_setting.enabled","value":true}]}`,
	))
	ctx.Request.Header.Set("Content-Type", "application/json")
	UpdateOptionsBulk(ctx)

	require.Contains(t, recorder.Body.String(), `"success":true`)
	require.Equal(t, "2026000000000001", setting.AppId)
	require.True(t, setting.Enabled)
}
