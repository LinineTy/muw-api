// @muw-owned
package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 套餐级续费开关（allow_renew）与短周期自动续费的三条契约：
//   - nil / 缺失 = 允许（新列上线不能改变存量行为）。
//   - 一期 ≤ 24h 的订阅绝不能被自动续费任务续期：到期窗口判据含等号，一天订阅
//     创建时就落在候选集里，续一次就变两天。
//   - 关掉续费的套餐，存量 auto_renew 行不产生"续费失败"脏标记，而是把开关关掉。

func TestPlanRenewAllowedDefaults(t *testing.T) {
	plan := &SubscriptionPlan{}
	assert.True(t, plan.RenewAllowed(), "allow_renew 为 nil 时必须按允许处理")

	disabled := false
	plan.AllowRenew = &disabled
	assert.False(t, plan.RenewAllowed())

	enabled := true
	plan.AllowRenew = &enabled
	assert.True(t, plan.RenewAllowed())

	var nilPlan *SubscriptionPlan
	assert.True(t, nilPlan.RenewAllowed())
}

func TestAutoRenewSkipsShortPeriodSubscription(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 7901, &SubscriptionPlan{
		Title: "trial-1d", PriceAmount: 0,
		DurationUnit: SubscriptionDurationDay, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"hour","value":6,"limit":1000}]`,
	})
	// 一天有效期的订阅：end_time 正好等于候选窗口上界（now+24h），条件含等号即命中。
	seedQuotaSub(t, 7902, &UserSubscription{
		UserId: 791, PlanId: 7901, Status: "active", AutoRenew: true,
		StartTime: now, EndTime: now + 86400,
		WeekStartAt:  weekStartUnix(time.Unix(now, 0)),
		MonthStartAt: monthStartUnix(time.Unix(now, 0)),
	})

	_, err := AutoRenewDueSubscriptions(100)
	require.NoError(t, err)

	after := getSubByID(t, 7902)
	assert.EqualValues(t, now+86400, after.EndTime, "短周期订阅不得被自动续费")
	assert.False(t, after.AutoRenew, "短周期订阅的自动续费开关应被关掉")
	assert.False(t, after.AutoRenewFailed, "不该留下给用户看的失败标记")
}

func TestAutoRenewSkipsPlanWithRenewDisabled(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	disabled := false
	seedQuotaPlan(t, 7911, &SubscriptionPlan{
		Title: "no-renew", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		AllowRenew:      &disabled,
		ResetWindowsRaw: `[{"unit":"period","value":1,"limit":1000}]`,
	})
	seedQuotaSub(t, 7912, &UserSubscription{
		UserId: 792, PlanId: 7911, Status: "active", AutoRenew: true,
		StartTime: now - 30*24*3600, EndTime: now + 3600,
		WeekStartAt:  weekStartUnix(time.Unix(now, 0)),
		MonthStartAt: monthStartUnix(time.Unix(now, 0)),
	})

	_, err := AutoRenewDueSubscriptions(100)
	require.NoError(t, err)

	after := getSubByID(t, 7912)
	assert.EqualValues(t, now+3600, after.EndTime, "关闭续费的套餐不得被自动续费")
	assert.False(t, after.AutoRenew)
	assert.False(t, after.AutoRenewFailed)
}

func TestAdminResetUserSubscriptionWindow(t *testing.T) {
	truncateTables(t)

	now := GetDBTimestamp()
	seedQuotaPlan(t, 7921, &SubscriptionPlan{
		Title: "two-windows", PriceAmount: 20,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"hour","value":6,"limit":1000},{"unit":"period","value":1,"limit":5000}]`,
	})
	seedQuotaSub(t, 7922, &UserSubscription{
		UserId: 793, PlanId: 7921, Status: "active",
		StartTime: now - 10*24*3600, EndTime: now + 20*24*3600,
		WindowState:  windowStateJSON(windowEntry(0, 900, now-3600, now+5*3600), windowEntry(1, 4000, now-3600, 0)),
		PeriodUsed:   12345,
		WeekStartAt:  weekStartUnix(time.Unix(now, 0)),
		MonthStartAt: monthStartUnix(time.Unix(now, 0)),
	})

	result, err := AdminResetUserSubscriptionWindow(7922, 0)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.EqualValues(t, 900, result.FreedQuota, "重置前已用量应作为释放额度回传")
	assert.EqualValues(t, 1000, result.WindowLimit)

	after := getSubByID(t, 7922)
	states := windowStatesOf(t, after)
	assert.Zero(t, states[0].CycleUsed, "重置后窗口计数清零")
	assert.Greater(t, states[0].NextResetAt, now, "next_reset_at 必须按 cadence 重算，不能写 0")
	assert.EqualValues(t, 4000, states[1].CycleUsed, "只动请求的那一个窗口")
	assert.EqualValues(t, 12345, after.PeriodUsed, "period_used 是钱账，重置窗口不得清零")

	// 当期上限窗口：重置只发一份新额度，边界仍在期末 ⇒ next_reset_at 保持 0（封顶语义）。
	_, err = AdminResetUserSubscriptionWindow(7922, 1)
	require.NoError(t, err)
	after = getSubByID(t, 7922)
	states = windowStatesOf(t, after)
	assert.Zero(t, states[1].CycleUsed)
	assert.Zero(t, states[1].NextResetAt, "当期上限窗口的边界在期末，越过 EndTime 即封顶")

	// 越界序号必须被拒（防前端传错下标改到别的窗口）。
	_, err = AdminResetUserSubscriptionWindow(7922, 9)
	require.Error(t, err)
}
