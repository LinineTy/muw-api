// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 到期推进必须留在原来的时间网格上：基准是"上一次边界"，不是维护任务跑到的那一刻。
// 用 now 当基准时每个周期都会往后推 ≤tick 的量（6 小时窗一年能滑两小时），任务停摆
// 或批次积压后更是一次性永久后移。
func TestAdvanceWindowKeepsGridOnTickLatency(t *testing.T) {
	plan := &SubscriptionPlan{
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"week","value":1,"limit":2000}]`,
	}
	w := plan.ResetWindows()[0]
	require.Equal(t, SubscriptionWindowUnitWeek, w.Unit)

	const boundary = int64(1_800_000_000)
	const week = int64(7 * 86400)
	subStart, end := boundary-30*86400, boundary+60*week
	s := &WindowState{Idx: 0, CycleUsed: 500, CycleStartAt: boundary - week, NextResetAt: boundary}

	changed := advanceWindowState(w, s, boundary+5, end, plan, subStart)
	require.True(t, changed, "过期窗口要推进")
	assert.EqualValues(t, 0, s.CycleUsed, "计数清零")
	assert.Equal(t, boundary, s.CycleStartAt, "新周期从刚跨过的那个边界起算")
	assert.Equal(t, boundary+week, s.NextResetAt, "边界留在原网格上，不随 tick 迟到 5 秒后移")
}

// 维护任务停摆很久后追上：一次跨过多个周期，落点仍然是网格上的点（不是 now）。
func TestAdvanceWindowCatchesUpMultipleCycles(t *testing.T) {
	plan := &SubscriptionPlan{
		DurationUnit: SubscriptionDurationMonth, DurationValue: 12,
		ResetWindowsRaw: `[{"unit":"week","value":1,"limit":2000}]`,
	}
	w := plan.ResetWindows()[0]
	const boundary = int64(1_800_000_000)
	const week = int64(7 * 86400)
	s := &WindowState{Idx: 0, CycleUsed: 700, CycleStartAt: boundary - week, NextResetAt: boundary}

	now := boundary + 20*86400 // 边界过去 20 天
	changed := advanceWindowState(w, s, now, boundary+400*86400, plan, boundary-40*86400)
	require.True(t, changed)
	assert.Equal(t, boundary+2*week, s.CycleStartAt, "跨过两个整周期后停在最后一个边界")
	assert.Equal(t, boundary+3*week, s.NextResetAt)
	assert.Greater(t, s.NextResetAt, now)
}

// 顺延后越过订阅 EndTime ⇒ 封顶：NextResetAt 归 0，计数从该边界继续累计。
func TestAdvanceWindowCapsWhenBoundaryPassesEndTime(t *testing.T) {
	plan := &SubscriptionPlan{
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
		ResetWindowsRaw: `[{"unit":"week","value":1,"limit":2000}]`,
	}
	w := plan.ResetWindows()[0]
	const boundary = int64(1_800_000_000)
	const week = int64(7 * 86400)
	s := &WindowState{Idx: 0, CycleUsed: 300, CycleStartAt: boundary - week, NextResetAt: boundary}

	changed := advanceWindowState(w, s, boundary+3600, boundary+3*86400, plan, boundary-20*86400)
	require.True(t, changed)
	assert.Equal(t, boundary, s.CycleStartAt)
	assert.Zero(t, s.NextResetAt, "边界已越过 EndTime ⇒ 封顶")
}
