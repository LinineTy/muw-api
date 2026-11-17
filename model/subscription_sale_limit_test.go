// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 套餐级售出上限：按全部历史订阅计（含已过期），达到后新购买被拒。
func TestPlanSaleLimitCountsAllSubscriptions(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 7301, &SubscriptionPlan{
		Title: "sale-limit", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		MaxPurchaseTotal: 2,
	})
	require.NoError(t, DB.Create(&User{Id: 831, Username: "sale-limit-a"}).Error)
	require.NoError(t, DB.Create(&UserSubscription{
		Id: 7311, UserId: 831, PlanId: 7301, Status: "expired",
		StartTime: now - 10*86400, EndTime: now - 9*86400,
	}).Error)
	require.NoError(t, DB.Create(&UserSubscription{
		Id: 7312, UserId: 831, PlanId: 7301, Status: "active",
		StartTime: now - 86400, EndTime: now + 29*86400,
	}).Error)

	plan, err := GetSubscriptionPlanById(7301)
	require.NoError(t, err)
	_, err = CreateUserSubscriptionFromPlanTx(DB, 831, plan, "order")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "售出上限")
}

// 套餐级同时生效上限：只数生效中的订阅，已过期的让出名额。
func TestPlanActiveLimitFreesExpiredSlots(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 7302, &SubscriptionPlan{
		Title: "active-limit", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		MaxActiveTotal: 1,
	})
	require.NoError(t, DB.Create(&User{Id: 833, Username: "active-limit-a"}).Error)
	live := &UserSubscription{
		Id: 7321, UserId: 833, PlanId: 7302, Status: "active",
		StartTime: now - 86400, EndTime: now + 29*86400,
	}
	require.NoError(t, DB.Create(live).Error)

	plan, err := GetSubscriptionPlanById(7302)
	require.NoError(t, err)
	_, err = CreateUserSubscriptionFromPlanTx(DB, 833, plan, "order")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "同时生效数量")

	// 让占位的那条过期：名额释放，可以购买。
	require.NoError(t, DB.Model(&UserSubscription{}).Where("id = ?", live.Id).
		Update("end_time", now-3600).Error)
	sub, err := CreateUserSubscriptionFromPlanTx(DB, 833, plan, "order")
	require.NoError(t, err)
	require.NotZero(t, sub.Id)
}

// 默认 0 = 不限：未配置名额时连续创建不受影响。
func TestPlanSaleLimitsDefaultUnlimited(t *testing.T) {
	truncateTables(t)

	seedQuotaPlan(t, 7303, &SubscriptionPlan{
		Title: "no-limit", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
	})
	require.NoError(t, DB.Create(&User{Id: 835, Username: "no-limit-a"}).Error)
	plan, err := GetSubscriptionPlanById(7303)
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		_, err := CreateUserSubscriptionFromPlanTx(DB, 835, plan, "order")
		require.NoError(t, err)
	}
	var count int64
	require.NoError(t, DB.Model(&UserSubscription{}).Where("plan_id = ?", 7303).Count(&count).Error)
	assert.EqualValues(t, 3, count)
}

// 人工发放与应用其它创建路径同规则：名额用尽后同样被拒，避免绕过上限造出超卖状态。
func TestPlanSaleLimitAppliesToAdminBind(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 7304, &SubscriptionPlan{
		Title: "admin-limit", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		MaxPurchaseTotal: 1,
	})
	require.NoError(t, DB.Create(&User{Id: 836, Username: "admin-limit-a"}).Error)
	require.NoError(t, DB.Create(&UserSubscription{
		Id: 7331, UserId: 836, PlanId: 7304, Status: "expired",
		StartTime: now - 40*86400, EndTime: now - 10*86400,
	}).Error)

	_, err := AdminBindSubscription(836, 7304, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "售出上限")
}
