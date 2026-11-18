// @muw-owned
package model

// SubscriptionCompletedHook 订阅订单交付成功后调用（service 注册发通知）。
var SubscriptionCompletedHook func(userId int, planTitle, action string)

// SubscriptionExpiredHook 订阅到期（含批量维护与请求路径惰性过期）后调用。
var SubscriptionExpiredHook func(userId, count int, groupAfter string)

// SubscriptionAutoRenewFailedHook 自动续费失败并已打上失败标记时调用。
var SubscriptionAutoRenewFailedHook func(userId int, planTitle, reason string)

// SubscriptionsExpiringWithin 返回将在 within 秒内到期、未开自动续费的活跃订阅。
func SubscriptionsExpiringWithin(within int64, limit int) ([]UserSubscription, error) {
	now := GetDBTimestamp()
	if limit <= 0 {
		limit = 200
	}
	var subs []UserSubscription
	err := DB.Where("status = ? AND end_time > ? AND end_time <= ? AND auto_renew = ?",
		"active", now, now+within, false).
		Order("end_time asc, id asc").Limit(limit).Find(&subs).Error
	return subs, err
}
