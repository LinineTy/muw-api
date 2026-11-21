// @muw-owned
package service

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// NotifyUserEvent 给单个用户发一条事件通知（带站点模板覆盖与用户通道设置）。
// dedupeKey 非空时按 (类型, 键, 用户) 幂等，重复事件不会再次打扰。
func NotifyUserEvent(userId int, notifyType, title, content string, vars map[string]string, dedupeKey string) error {
	if userId <= 0 {
		return nil
	}
	if dedupeKey != "" {
		reserved, err := model.ReserveNotifyDelivery(notifyType, dedupeKey, userId)
		if err != nil {
			common.SysLog(common.LogText("failed to reserve notify delivery %s/%s for user %d: %s", notifyType, dedupeKey, userId, err.Error()))
			return err
		}
		if !reserved {
			return nil
		}
	}
	user, err := model.GetUserById(userId, false)
	if err != nil {
		common.SysLog(common.LogText("failed to load user %d for notify %s: %s", userId, notifyType, err.Error()))
		return err
	}
	data := dto.NewNotify(notifyType, title, content, nil).WithVars(vars)
	if err := NotifyUser(user.Id, user.NotificationEmail(), user.GetSetting(), data); err != nil {
		common.SysLog(common.LogText("failed to notify user %d (%s): %s", userId, notifyType, err.Error()))
		return err
	}
	return nil
}

// init 注册充值订单关闭（失败/过期）的投递：model 不能反向依赖 service，
// 用回调把通知接在状态变更提交之后。
func init() {
	model.CreditScoreChangeHook = func(userId, applied, newBalance int, reason string) {
		content := fmt.Sprintf("你的信用分因「%s」扣减 %d 分，当前 %d 分。", reason, applied, newBalance)
		_ = NotifyUserEvent(userId, dto.NotifyTypeCreditChange, "信用分已变更", content,
			map[string]string{"delta": fmt.Sprintf("-%d", applied), "score": fmt.Sprintf("%d", newBalance), "reason": reason},
			fmt.Sprintf("credit-deduct:%d:%d", userId, time.Now().UnixNano()))
	}
	model.TopUpStatusChangeHook = func(topUp *model.TopUp, status string) {
		if topUp == nil || topUp.UserId <= 0 {
			return
		}
		label := "已失败"
		if status == common.TopUpStatusExpired {
			label = "已过期"
		}
		amount := fmt.Sprintf("%.2f", topUp.Money)
		content := fmt.Sprintf("订单 %s（%s）状态为%s，额度未到账。\n可以重新发起支付；如已扣款未到账，请联系管理员。", topUp.TradeNo, amount, label)
		_ = NotifyUserEvent(topUp.UserId, dto.NotifyTypePaymentFailed, "充值订单未完成："+topUp.TradeNo, content,
			map[string]string{"trade_no": topUp.TradeNo, "amount": amount, "status": label},
			"topup-closed:"+topUp.TradeNo+":"+status)
	}
}
