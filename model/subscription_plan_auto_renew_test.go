// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 「关闭套餐续费前的影响面」两件事必须说准：数的是活跃订阅里仍开着 auto_renew 的行，
// 而且关闭动作只动 auto_renew、不碰状态与账本。
func TestPlanAutoRenewStatAndDisable(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 8101, &SubscriptionPlan{
		Title: "renew-stat", PriceAmount: 5,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"period","value":1,"limit":100000}]`,
	})
	base := func(id, userId int, status string, autoRenew bool) *UserSubscription {
		return &UserSubscription{
			Id: id, UserId: userId, PlanId: 8101, Status: status, AutoRenew: autoRenew,
			StartTime: now - 3600, EndTime: now + 86400*10,
		}
	}
	// 两条开着自动续费的活跃订阅、一条关着的、一条已过期的（不计入）。
	seedQuotaSub(t, 8102, base(8102, 811, "active", true))
	seedQuotaSub(t, 8103, base(8103, 812, "active", true))
	seedQuotaSub(t, 8104, base(8104, 813, "active", false))
	seedQuotaSub(t, 8105, base(8105, 814, "expired", true))

	stat, err := GetPlanAutoRenewStat(8101)
	require.NoError(t, err)
	assert.EqualValues(t, 3, stat.ActiveCount, "活跃订阅应只数 active")
	assert.EqualValues(t, 2, stat.AutoRenewCount, "开着自动续费的应只数 active + auto_renew")

	disabled, err := DisablePlanAutoRenew(8101)
	require.NoError(t, err)
	assert.EqualValues(t, 2, disabled.AffectedCount, "返回的应是实际被关闭的条数")
	assert.EqualValues(t, 0, disabled.AutoRenewCount, "剩余开着自动续费的条数应已归零")

	// 计数归零，订阅本身状态与时长不动，过期那条也没被顺手改。
	after, err := GetPlanAutoRenewStat(8101)
	require.NoError(t, err)
	assert.EqualValues(t, 3, after.ActiveCount)
	assert.EqualValues(t, 0, after.AutoRenewCount)

	var expired UserSubscription
	require.NoError(t, DB.First(&expired, 8105).Error)
	assert.True(t, expired.AutoRenew, "非活跃订阅不在处理范围内")
	assert.Equal(t, "expired", expired.Status)

	var one UserSubscription
	require.NoError(t, DB.First(&one, 8102).Error)
	assert.False(t, one.AutoRenew)
	assert.Equal(t, "active", one.Status)
	assert.EqualValues(t, now+86400*10, one.EndTime)
}
