// @muw-owned
package controller

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/shopspring/decimal"
)

// notifyTopUpCredited 充值到账通知（epay 回调 / 管理员补单共用），按订单号幂等。
func notifyTopUpCredited(tradeNo string) {
	topUp := model.GetTopUpByTradeNo(tradeNo)
	if topUp == nil || topUp.UserId <= 0 || topUp.Amount <= 0 {
		return
	}
	credited, err := common.WalletQuotaFromDecimalStrict(
		decimal.NewFromInt(topUp.Amount).Mul(decimal.NewFromFloat(common.QuotaPerUnit)))
	if err != nil || credited <= 0 {
		return
	}
	user, err := model.GetUserById(topUp.UserId, false)
	if err != nil {
		return
	}
	amount := logger.FormatUserQuota(credited)
	balance := logger.FormatUserQuota(user.Quota)
	content := fmt.Sprintf("订单 %s 的充值已到账，本次增加 %s。\n当前余额：%s。", tradeNo, amount, balance)
	_ = service.NotifyUserEvent(user.Id, dto.NotifyTypeTopUpSuccess, "充值已到账", content,
		map[string]string{"amount": amount, "balance": balance, "trade_no": tradeNo},
		"topup-success:"+tradeNo)
}

// notifyRedemptionClaimed 领取兑换码成功通知，同一码对同一用户只发一次。
func notifyRedemptionClaimed(userId, redemptionId, quota int) {
	name := fmt.Sprintf("#%d", redemptionId)
	if code, err := model.GetRedemptionById(redemptionId); err == nil && code != nil && code.Name != "" {
		name = code.Name
	}
	balance := ""
	if user, err := model.GetUserById(userId, false); err == nil {
		balance = logger.FormatUserQuota(user.Quota)
	}
	amount := logger.FormatUserQuota(quota)
	content := fmt.Sprintf("兑换码「%s」已领取成功，本次到账 %s。\n当前余额：%s。", name, amount, balance)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeRedemptionClaim, "兑换码已领取："+name, content,
		map[string]string{"name": name, "quota": amount, "balance": balance},
		fmt.Sprintf("redemption-claim:%d:%d", redemptionId, userId))
}

// notifyQuotaAdjusted 管理员手动调整额度后的通知（金额变化对用户是强感知事件）。
func notifyQuotaAdjusted(adjustment *model.UserQuotaAdjustment) {
	if adjustment == nil {
		return
	}
	before := logger.FormatUserQuota(adjustment.Before)
	after := logger.FormatUserQuota(adjustment.After)
	delta := adjustment.After - adjustment.Before
	deltaText := "+" + logger.FormatUserQuota(delta)
	if delta < 0 {
		deltaText = "-" + logger.FormatUserQuota(-delta)
	}
	content := fmt.Sprintf("钱包额度已由 %s 调整为 %s（%s）。\n如非本人预期，请联系站点管理员。", before, after, deltaText)
	_ = service.NotifyUserEvent(adjustment.UserID, dto.NotifyTypeQuotaAdjusted, "你的钱包额度已被调整", content,
		map[string]string{"before": before, "after": after, "delta": deltaText}, "")
}

// notifySpacePurchased 云空间购买成功通知。
func notifySpacePurchased(userId, cost int, mb int64) {
	balance := ""
	if user, err := model.GetUserById(userId, false); err == nil {
		balance = logger.FormatUserQuota(user.Quota)
	}
	amount := logger.FormatUserQuota(cost)
	capacity := fmt.Sprintf("%d MB", mb)
	content := fmt.Sprintf("已购买云空间 %s，本次扣除 %s。\n当前余额：%s。", capacity, amount, balance)
	_ = service.NotifyUserEvent(userId, dto.NotifyTypeSpacePurchase, "云空间已扩容", content,
		map[string]string{"capacity": capacity, "amount": amount, "balance": balance}, "")
}
