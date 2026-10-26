package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 展示层窗口状态回归：窗口状态原先只在预扣时推进，续费或长时间不用的订阅会一直
// 读到过期快照 —— 重置时间停在过去，本该按周重置的窗口被判成「总上限」
// （用户看到同一张订阅卡上出现两个「总上限」）。
// 列表接口应在返回的副本上把窗口推进到 now，且**不落库**。
//
// 后端契约（calcWindowNextReset）：当期上限窗口（period）重置点 = 本计费周期结束的下一秒，
// limit 每期一份；只有最后一期（周期结束点超出 EndTime）才是封顶（next_reset_at=0）。
// 时长窗口按自身时长走，不被计费周期钳位。
func TestSubscriptionSummaryReArmsStaleWindows(t *testing.T) {
	truncateTables(t)

	const userID, planID, subID = 791, 7901, 7902
	now := GetDBTimestamp()
	plan := &SubscriptionPlan{
		Title: "nebula", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"hour","value":6,"limit":1000},{"unit":"week","value":1,"limit":2000},{"unit":"period","value":1,"limit":3000}]`,
	}
	seedQuotaPlan(t, planID, plan)
	start := now - 10*86400
	seedQuotaSub(t, subID, &UserSubscription{
		UserId: userID, PlanId: planID, Status: "active",
		StartTime: start, EndTime: now + 50*86400,
		WindowState: windowStateJSON(
			windowEntry(0, 12, now-3600, now+5*3600),
			// 上次算边界时订阅只剩不到 7 天 ⇒ 判成封顶；续费把 EndTime 拉长后没有请求，
			// 状态就一直停在封顶态（展示层于是多出一条「总上限」）。
			windowEntry(1, 500, now-2*86400, 0),
			windowEntry(2, 700, start, 0),
		),
	})

	summaries, err := GetAllUserSubscriptions(userID)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	returned := summaries[0].Subscription
	states := returned.WindowStates()
	require.Len(t, states, 3)

	// 周窗口：边界早在 EndTime 之内，应恢复按周重置。
	assert.Greater(t, states[1].NextResetAt, now, "续费后的周窗口应恢复重置")

	// 当期上限窗口：重置点 = 当前周期结束的下一秒（不是 0）。
	_, periodEnd, ok := subscriptionPeriodBounds(now, plan, start)
	require.True(t, ok)
	assert.EqualValues(t, periodEnd+1, states[2].NextResetAt, "当期上限按周期边界重置")

	// 只读推进：库里的状态不该被列表接口改写（写回由预扣那条带行锁的路径负责）。
	persisted := getSubByID(t, subID)
	stored := persisted.WindowStates()
	require.Len(t, stored, 3)
	assert.Zero(t, stored[1].NextResetAt, "列表接口不应写库")
}

// 最后一期：长窗口仍是封顶（不给新额度），周窗口照常恢复。
func TestSubscriptionSummaryKeepsLongWindowCappedInLastPeriod(t *testing.T) {
	truncateTables(t)

	const userID, planID, subID = 793, 7903, 7904
	now := GetDBTimestamp()
	start := now - 20*86400
	seedQuotaPlan(t, planID, &SubscriptionPlan{
		Title: "nebula-last", PriceAmount: 10,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"week","value":1,"limit":2000},{"unit":"period","value":1,"limit":3000}]`,
	})
	seedQuotaSub(t, subID, &UserSubscription{
		UserId: userID, PlanId: planID, Status: "active",
		StartTime: start, EndTime: now + 10*86400, // 只剩 10 天：不足一个完整的 12 个月窗口
		WindowState: windowStateJSON(
			windowEntry(0, 2000, now-2*86400, 0),
			windowEntry(1, 3000, start, 0),
		),
	})

	summaries, err := GetAllUserSubscriptions(userID)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	returned := summaries[0].Subscription
	states := returned.WindowStates()
	require.Len(t, states, 2)

	assert.Greater(t, states[0].NextResetAt, now, "周窗口恢复重置")
	assert.EqualValues(t, 0, states[1].NextResetAt, "12 个月窗口在最后一期仍封顶")
}
