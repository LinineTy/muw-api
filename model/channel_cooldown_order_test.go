// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
)

func cooldownOrderTestChannel(id int, priority int64) *Channel {
	p := priority
	w := uint(0)
	return &Channel{Id: id, Priority: &p, Weight: &w}
}

// 冷却不能改变档位结构：主渠道（30）→ 备选（20）→ 兜底（0）的顺序，
// 无论哪一档进了冷却都要保持不变，否则重试链路会跳档。
func TestChannelCooldownKeepsFallbackOrder(t *testing.T) {
	previousMemoryCache := common.MemoryCacheEnabled
	previousIDs := channelsIDM
	previousMap := group2model2channels
	common.MemoryCacheEnabled = true
	resetChannelCooldowns()
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemoryCache
		channelsIDM = previousIDs
		group2model2channels = previousMap
		resetChannelCooldowns()
	})

	primary := cooldownOrderTestChannel(101, 30)
	backup := cooldownOrderTestChannel(102, 20)
	fallback := cooldownOrderTestChannel(103, 0)
	channelsIDM = map[int]*Channel{101: primary, 102: backup, 103: fallback}
	group2model2channels = map[string]map[string][]int{
		"g": {"m": {101, 102, 103}},
	}

	selectAt := func(retry int) int {
		channel, err := GetRandomSatisfiedChannel("g", "m", retry, nil)
		if err != nil {
			t.Fatalf("retry %d: %v", retry, err)
		}
		if channel == nil {
			t.Fatalf("retry %d: no channel", retry)
		}
		return channel.Id
	}

	// 主渠道进冷却：三档顺序不变，第一轮仍然先打主渠道。
	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(101)
	}
	for retry, want := range []int{101, 102, 103} {
		if got := selectAt(retry); got != want {
			t.Fatalf("primary cooling: retry %d selected %d, want %d", retry, got, want)
		}
	}

	// 备选进冷却：第二轮不能被挤到兜底上去。
	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(102)
	}
	if got := selectAt(1); got != 102 {
		t.Fatalf("backup cooling must not shift the ladder, retry 1 selected %d", got)
	}
}

// 同一档内有多条渠道时，冷却仍然在档内生效。
func TestChannelCooldownStillSkipsWithinOneTier(t *testing.T) {
	previousMemoryCache := common.MemoryCacheEnabled
	previousIDs := channelsIDM
	previousMap := group2model2channels
	common.MemoryCacheEnabled = true
	resetChannelCooldowns()
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemoryCache
		channelsIDM = previousIDs
		group2model2channels = previousMap
		resetChannelCooldowns()
	})

	a := cooldownOrderTestChannel(201, 10)
	b := cooldownOrderTestChannel(202, 10)
	channelsIDM = map[int]*Channel{201: a, 202: b}
	group2model2channels = map[string]map[string][]int{"g": {"m": {201, 202}}}

	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(201)
	}
	for i := 0; i < 5; i++ {
		channel, err := GetRandomSatisfiedChannel("g", "m", 0, nil)
		if err != nil || channel == nil {
			t.Fatalf("select: %v %v", channel, err)
		}
		if channel.Id != 202 {
			t.Fatalf("cooling channel inside the same tier should be skipped, got %d", channel.Id)
		}
	}
}

// 开关关闭时既不记账也不摘渠道。
func TestChannelCooldownSwitchOff(t *testing.T) {
	previous := common.ChannelCooldownEnabled
	common.ChannelCooldownEnabled = false
	resetChannelCooldowns()
	t.Cleanup(func() {
		common.ChannelCooldownEnabled = previous
		resetChannelCooldowns()
	})

	for i := 0; i < 10; i++ {
		NoteChannelRateLimited(301)
	}
	if channelCoolingDown(301) {
		t.Fatalf("cooldown must stay disabled when the switch is off")
	}
	if got := skipCoolingDownChannels([]int{301, 302}); len(got) != 2 {
		t.Fatalf("switch off must keep every candidate, got %v", got)
	}
}
