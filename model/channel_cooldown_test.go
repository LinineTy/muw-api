// @muw-owned
package model

import "testing"

func TestChannelCooldownStreakAndSkip(t *testing.T) {
	ResetChannelCooldowns()
	t.Cleanup(ResetChannelCooldowns)

	// 未达阈值：不进冷却，候选原样。
	for i := 0; i < channelRateLimitCooldownStreak-1; i++ {
		NoteChannelRateLimited(1)
	}
	if channelCoolingDown(1) {
		t.Fatalf("channel 1 must not cool down before the streak threshold")
	}
	if got := skipCoolingDownChannels([]int{1, 2}); len(got) != 2 {
		t.Fatalf("no channel should be skipped yet, got %v", got)
	}

	// 再命中一次到达阈值：进冷却，候选里被摘掉。
	NoteChannelRateLimited(1)
	if !channelCoolingDown(1) {
		t.Fatalf("channel 1 should be cooling down after reaching the threshold")
	}
	if got := skipCoolingDownChannels([]int{1, 2}); len(got) != 1 || got[0] != 2 {
		t.Fatalf("channel 1 should be skipped, got %v", got)
	}

	// 成功一次即解除。
	NoteChannelSuccess(1)
	if channelCoolingDown(1) {
		t.Fatalf("success must clear the cooldown")
	}

	// 全部在冷却时不摘：宁可试一次也不要报无可用渠道。
	ResetChannelCooldowns()
	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(7)
		NoteChannelRateLimited(8)
	}
	if got := skipCoolingDownChannels([]int{7, 8}); len(got) != 2 {
		t.Fatalf("all cooling down must keep every candidate, got %v", got)
	}
}
