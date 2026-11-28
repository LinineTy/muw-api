// @muw-owned
package controller

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/smartwalle/alipay/v3"
)

const (
	alipayModePage = "page"
	alipayModeWap  = "wap"
	alipayModeQR   = "qr"
)

// alipayMode 支付方式的 mode 字段优先；没配时按 UA 在电脑网站支付与手机网站支付之间分流。
func alipayMode(c *gin.Context, method map[string]string) string {
	switch mode := strings.ToLower(strings.TrimSpace(method["mode"])); mode {
	case alipayModeQR, alipayModePage, alipayModeWap:
		return mode
	}
	ua := strings.ToLower(c.Request.UserAgent())
	for _, token := range []string{"mobile", "android", "iphone", "ipad", "ipod", "harmonyos"} {
		if strings.Contains(ua, token) {
			return alipayModeWap
		}
	}
	return alipayModePage
}

// requestAlipayPayment 支付宝官方直连下单：跳转收银台或返回扫码码串。
func requestAlipayPayment(c *gin.Context, req EpayRequest, payMoney float64, method map[string]string) {
	ctx := c.Request.Context()
	userId := c.GetInt("id")
	if _, err := service.GetAlipayClient(); err != nil {
		logger.LogError(ctx, common.LogText("Alipay client unavailable user_id=%d error=%q", userId, err.Error()))
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}

	setting := operation_setting.GetAlipaySetting()
	mode := alipayMode(c, method)
	callBackAddress := strings.TrimRight(service.GetCallbackAddress(), "/")
	notifyUrl := callBackAddress + "/api/user/alipay/notify"
	returnUrl := paymentReturnPath("/usage-logs")
	tradeNo := fmt.Sprintf("USR%dNO%s%d", userId, common.GetRandomString(6), time.Now().Unix())
	amount := decimal.NewFromFloat(payMoney).Round(2)
	subject := setting.OrderSubject(common.SystemName)

	topUp := &model.TopUp{
		UserId:          userId,
		Amount:          topUpStoredAmount(req.Amount),
		Money:           payMoney,
		TradeNo:         tradeNo,
		PaymentMethod:   req.PaymentMethod,
		PaymentProvider: model.PaymentProviderAlipay,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	// 先落待支付订单再调支付宝：回调只认库里的单号，顺序反了会出现「付了钱库里没单」。
	if err := topUp.Insert(); err != nil {
		logger.LogError(ctx, common.LogText("Alipay failed to create top-up order user_id=%d trade_no=%s error=%q", userId, tradeNo, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}

	fail := func(step string, err error) {
		logger.LogError(ctx, common.LogText("Alipay order failed step=%s user_id=%d trade_no=%s amount=%d money=%.2f mode=%s error=%q", step, userId, tradeNo, req.Amount, payMoney, mode, err.Error()))
		if closeErr := model.UpdatePendingTopUpStatus(tradeNo, model.PaymentProviderAlipay, common.TopUpStatusFailed); closeErr != nil {
			logger.LogError(ctx, common.LogText("Alipay failed to close pending order trade_no=%s error=%q", tradeNo, closeErr.Error()))
		}
		paymentError(c, common.NewMessage("Failed to start payment"))
	}

	if mode == alipayModeQR {
		qrCode, err := service.AlipayPrecreate(ctx, tradeNo, subject, amount, notifyUrl)
		if err != nil {
			fail("precreate", err)
			return
		}
		logger.LogInfo(ctx, common.LogText("Alipay qr order created user_id=%d trade_no=%s money=%.2f", userId, tradeNo, payMoney))
		c.JSON(http.StatusOK, gin.H{
			"message": "success",
			"url":     "",
			"data": gin.H{
				"mode":       "qrcode",
				"trade_no":   tradeNo,
				"qr_code":    qrCode,
				"expires_in": service.AlipayTimeoutSeconds(),
			},
		})
		return
	}

	payURL, err := service.AlipayPagePayURL(tradeNo, subject, amount, notifyUrl, returnUrl, mode == alipayModeWap)
	if err != nil {
		fail("page_pay", err)
		return
	}
	logger.LogInfo(ctx, common.LogText("Alipay redirect order created user_id=%d trade_no=%s money=%.2f mode=%s", userId, tradeNo, payMoney, mode))
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"url":     payURL,
		"data": gin.H{
			"mode":     "redirect",
			"trade_no": tradeNo,
		},
	})
}

// AlipayNotify 支付宝异步通知：验签 + 校验商户身份 + 金额核对后入账，成功必须回纯文本 success。
func AlipayNotify(c *gin.Context) {
	ctx := c.Request.Context()
	if err := c.Request.ParseForm(); err != nil {
		logger.LogWarn(ctx, common.LogText("Alipay webhook unparsable body client_ip=%s error=%q", c.ClientIP(), err.Error()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	values := c.Request.PostForm
	if len(values) == 0 {
		values = c.Request.Form
	}
	notification, err := service.VerifyAlipayNotification(ctx, values)
	if err != nil {
		logger.LogWarn(ctx, common.LogText("Alipay webhook rejected reason=verify_failed client_ip=%s trade_no=%s error=%q", c.ClientIP(), values.Get("out_trade_no"), err.Error()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	setting := operation_setting.GetAlipaySetting()
	if notification.AppId != strings.TrimSpace(setting.AppId) {
		logger.LogWarn(ctx, common.LogText("Alipay webhook rejected reason=app_id_mismatch trade_no=%s app_id=%q", notification.OutTradeNo, notification.AppId))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	if sellerId := strings.TrimSpace(setting.SellerId); sellerId != "" && notification.SellerId != sellerId {
		logger.LogWarn(ctx, common.LogText("Alipay webhook rejected reason=seller_mismatch trade_no=%s seller_id=%q", notification.OutTradeNo, notification.SellerId))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	switch notification.TradeStatus {
	case alipay.TradeStatusSuccess, alipay.TradeStatusFinished:
		LockOrder(notification.OutTradeNo)
		defer UnlockOrder(notification.OutTradeNo)
		alreadyDone, err := model.RechargeAlipay(notification.OutTradeNo, notification.TotalAmount, c.ClientIP())
		if err != nil {
			switch {
			case errors.Is(err, model.ErrTopUpNotFound):
				logger.LogWarn(ctx, common.LogText("Alipay webhook order not found trade_no=%s", notification.OutTradeNo))
			case errors.Is(err, model.ErrPaymentMethodMismatch):
				logger.LogWarn(ctx, common.LogText("Alipay webhook provider mismatch trade_no=%s", notification.OutTradeNo))
			case errors.Is(err, model.ErrTopUpAmountMismatch):
				logger.LogError(ctx, common.LogText("Alipay webhook amount mismatch trade_no=%s paid=%s", notification.OutTradeNo, notification.TotalAmount))
			case errors.Is(err, model.ErrTopUpStatusInvalid):
				// 钱已付但本地订单不是待支付（被置失败/过期，或回调改过状态）：
				// 仍回 fail 让支付宝继续重试，同时把本地状态打出来，人工补单时一眼能看到。
				localStatus := ""
				if topUp := model.GetTopUpByTradeNo(notification.OutTradeNo); topUp != nil {
					localStatus = topUp.Status
				}
				logger.LogError(ctx, common.LogText("Alipay webhook paid but order is not pending trade_no=%s trade_status=%s local_status=%s", notification.OutTradeNo, notification.TradeStatus, localStatus))
			default:
				logger.LogError(ctx, common.LogText("Alipay webhook recharge failed trade_no=%s error=%q", notification.OutTradeNo, err.Error()))
			}
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		if alreadyDone {
			logger.LogInfo(ctx, common.LogText("Alipay duplicate webhook ignored trade_no=%s", notification.OutTradeNo))
		} else {
			notifyTopUpCredited(notification.OutTradeNo)
		}
	case alipay.TradeStatusClosed:
		// 交易关闭 = 未付款超时/用户取消，也可能是「付款后又全额退款」。
		// 只收尾仍在待支付的单；已成功的单不会被改写，只留错误日志供人工核对。
		err := model.UpdatePendingTopUpStatus(notification.OutTradeNo, model.PaymentProviderAlipay, common.TopUpStatusFailed)
		switch {
		case err == nil:
			logger.LogInfo(ctx, common.LogText("Alipay closed order marked failed trade_no=%s", notification.OutTradeNo))
		case errors.Is(err, model.ErrTopUpStatusInvalid):
			// 交易关闭落在已成功订单上，说明发生过全额退款：额度不会自动回收，
			// 用错误级别留痕，交由人工核对。
			logger.LogError(ctx, common.LogText("Alipay refund detected on a settled order trade_no=%s trade_status=%s", notification.OutTradeNo, notification.TradeStatus))
		case errors.Is(err, model.ErrTopUpNotFound), errors.Is(err, model.ErrPaymentMethodMismatch):
			logger.LogWarn(ctx, common.LogText("Alipay closed order not matched trade_no=%s error=%q", notification.OutTradeNo, err.Error()))
		default:
			logger.LogError(ctx, common.LogText("Alipay failed to close order trade_no=%s error=%q", notification.OutTradeNo, err.Error()))
		}
	default:
		logger.LogInfo(ctx, common.LogText("Alipay webhook ignored status trade_no=%s trade_status=%s", notification.OutTradeNo, notification.TradeStatus))
	}
	alipay.ACKNotification(c.Writer)
}

// AlipayOrderStatus 扫码支付期间前端轮询的订单状态，只允许查自己的单。
func GetTopUpStatus(c *gin.Context) {
	tradeNo := strings.TrimSpace(c.Query("trade_no"))
	if tradeNo == "" {
		common.ApiErrorMsg(c, "Invalid parameters")
		return
	}
	topUp := model.GetTopUpByTradeNo(tradeNo)
	if topUp == nil || topUp.UserId != c.GetInt("id") {
		common.ApiErrorMsg(c, "Top-up order not found")
		return
	}
	common.ApiSuccess(c, gin.H{
		"trade_no": topUp.TradeNo,
		"status":   topUp.Status,
		"amount":   topUp.Amount,
		"money":    topUp.Money,
		"provider": topUp.PaymentProvider,
	})
}
