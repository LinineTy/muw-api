package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 维护任务把到期/封顶的窗口推进到 now 并**落库**：读接口返回的是库里那份状态，
// 不落库的话"打开页面刷新"永远读到旧值（续费后周窗口停在封顶态、重置时间停在过去）。
func TestAdvanceActiveSubscriptionWindowsPersists(t *testing.T) {
	truncateTables(t)

	const userID, planID, subID = 796, 7961, 7962
	now := GetDBTimestamp()
	seedQuotaPlan(t, planID, &SubscriptionPlan{
		Title: "sweep", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"hour","value":6,"limit":1000},{"unit":"week","value":1,"limit":2000}]`,
	})
	seedQuotaSub(t, subID, &UserSubscription{
		UserId: userID, PlanId: planID, Status: "active",
		StartTime: now - 5*86400, EndTime: now + 20*86400,
		WindowState: windowStateJSON(
			// 6 小时窗口：边界早就过了，计数停在上一轮
			windowEntry(0, 900, now-2*3600, now-3600),
			// 周窗口：上一次算边界时订阅只剩不到 7 天 ⇒ 判成封顶，续费后一直没恢复
			windowEntry(1, 2000, now-2*86400, 0),
		),
	})

	advanced, err := AdvanceActiveSubscriptionWindows(200)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, advanced, 1, "过期窗口应被推进")

	after := getSubByID(t, subID)
	states := after.WindowStates()
	require.Len(t, states, 2)
	assert.EqualValues(t, 0, states[0].CycleUsed, "过期的 6 小时窗口计数重置")
	assert.Greater(t, states[0].NextResetAt, now, "6 小时窗口重新排期")
	assert.Greater(t, states[1].NextResetAt, now, "封顶的周窗口恢复重置")

	// 幂等：状态已经是对的，再跑一轮不该再写回。
	again, err := AdvanceActiveSubscriptionWindows(200)
	require.NoError(t, err)
	assert.Zero(t, again)
}
