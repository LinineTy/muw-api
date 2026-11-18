// @muw-owned
package service

import (
	"fmt"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func init() {
	model.SubscriptionCompletedHook = func(userId int, planTitle, action string) {
		endText := ""
		if subs, err := model.GetAllActiveUserSubscriptions(userId); err == nil && len(subs) > 0 && subs[0].Subscription != nil {
			endText = time.Unix(subs[0].Subscription.EndTime, 0).Format("2006-01-02 15:04")
		}
		content := fmt.Sprintf("订阅「%s」已完成%s。", planTitle, action)
		if endText != "" {
			content += fmt.Sprintf("\n当前有效期至 %s。", endText)
		}
		_ = NotifyUserEvent(userId, dto.NotifyTypeSubscriptionChanged, "订阅已"+action+"："+planTitle, content,
			map[string]string{"plan": planTitle, "action": action, "end_time": endText}, "")
	}
	model.SubscriptionExpiredHook = func(userId, count int, groupAfter string) {
		content := fmt.Sprintf("%d 条订阅已到期。", count)
		if groupAfter != "" {
			content += fmt.Sprintf("\n用户组已回落为 %s，可用模型可能随之变化。", groupAfter)
		}
		_ = NotifyUserEvent(userId, dto.NotifyTypeSubscriptionEnded, "订阅已到期", content,
			map[string]string{"plan": "", "end_time": "", "group_before": "", "group_after": groupAfter},
			fmt.Sprintf("sub-ended:%d:%s", userId, time.Now().Format("20060102")))
	}
	model.SubscriptionAutoRenewFailedHook = func(userId int, planTitle, reason string) {
		content := fmt.Sprintf("订阅「%s」的自动续费没有成功（%s），到期后将不再自动续期。\n补足余额后可以手动续费。", planTitle, reason)
		_ = NotifyUserEvent(userId, dto.NotifyTypeSubscriptionAutoRenewFailed, "自动续费失败："+planTitle, content,
			map[string]string{"plan": planTitle, "reason": reason},
			fmt.Sprintf("sub-autorenew-failed:%d:%s:%s", userId, planTitle, time.Now().Format("20060102")))
	}
}

// notifyExpiringSubscriptions 提醒 3 天内到期、未开自动续费的订阅：每个订阅每档一次。
func notifyExpiringSubscriptions() {
	subs, err := model.SubscriptionsExpiringWithin(3*86400, 300)
	if err != nil {
		common.SysLog(common.LogText("failed to scan expiring subscriptions: %s", err.Error()))
		return
	}
	now := time.Now()
	for _, sub := range subs {
		plan, err := model.GetSubscriptionPlanById(sub.PlanId)
		if err != nil || plan == nil {
			continue
		}
		days := int(math.Ceil(float64(sub.EndTime-now.Unix()) / 86400))
		if days < 1 {
			days = 1
		}
		if days > 3 {
			continue
		}
		endText := time.Unix(sub.EndTime, 0).Format("2006-01-02 15:04")
		content := fmt.Sprintf("订阅「%s」将在 %s 到期（剩 %d 天）。\n如需继续使用，请提前续费。", plan.Title, endText, days)
		_ = NotifyUserEvent(sub.UserId, dto.NotifyTypeSubscriptionExpiring, "订阅即将到期："+plan.Title, content,
			map[string]string{"plan": plan.Title, "end_time": endText, "days": fmt.Sprintf("%d", days)},
			fmt.Sprintf("sub-expiring:%d:%d:%d", sub.Id, sub.EndTime, days))
	}
}
