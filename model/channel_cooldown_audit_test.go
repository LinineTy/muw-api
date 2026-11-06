// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
)

// 审计链路要能说明"这次为什么没选它"：冷却中的渠道必须能被单独列出来（只读，不改选路）。
func TestCoolingDownChannelsReportsCoolingChannels(t *testing.T) {
	previousMemoryCache := common.MemoryCacheEnabled
	previousEnabled := common.ChannelCooldownEnabled
	previousIDs := channelsIDM
	previousMap := group2model2channels
	common.MemoryCacheEnabled = true
	common.ChannelCooldownEnabled = true
	resetChannelCooldowns()
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemoryCache
		common.ChannelCooldownEnabled = previousEnabled
		channelsIDM = previousIDs
		group2model2channels = previousMap
		resetChannelCooldowns()
	})

	channelsIDM = map[int]*Channel{
		201: cooldownOrderTestChannel(201, 30),
		202: cooldownOrderTestChannel(202, 20),
		203: cooldownOrderTestChannel(203, 0),
	}
	channelsIDM[201].Name = "primary"
	channelsIDM[202].Name = "backup"
	group2model2channels = map[string]map[string][]int{
		"g": {"m": {201, 202, 203}},
	}

	if got := CoolingDownChannels("g", "m"); len(got) != 0 {
		t.Fatalf("no channel is cooling down yet, got %v", got)
	}

	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(201)
	}
	got := CoolingDownChannels("g", "m")
	if len(got) != 1 || got[0].Id != 201 || got[0].Name != "primary" {
		t.Fatalf("want channel 201 (primary) cooling down, got %v", got)
	}

	// 成功一次即解除，列表跟着空掉。
	NoteChannelSuccess(201)
	if got := CoolingDownChannels("g", "m"); len(got) != 0 {
		t.Fatalf("cooldown cleared, got %v", got)
	}

	// 开关关掉时不做任何展示（免得面板显示一个已经不起作用的"冷却"）。
	common.ChannelCooldownEnabled = false
	for i := 0; i < channelRateLimitCooldownStreak; i++ {
		NoteChannelRateLimited(202)
	}
	if got := CoolingDownChannels("g", "m"); len(got) != 0 {
		t.Fatalf("disabled cooldown must not report anything, got %v", got)
	}
}
