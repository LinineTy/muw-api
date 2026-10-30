// @muw-owned
package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/model_guard"
)

// 渠道规则：时段命中即生效；余量规则只看状态表，没有状态时一律不生效。
func TestChannelRuleBlocksByTimeAndQuota(t *testing.T) {
	ResetModelGuardStateForTest()
	t.Cleanup(func() { model_guard.SetRulesForTest(nil) })

	allDay := model_guard.Rule{
		Id:       "chan-time",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Channels: []int{7},
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{0, 1, 2, 3, 4, 5, 6},
			From: "00:00",
			To:   "23:59",
		},
	}
	if !channelRuleBlocks(allDay, time.Now()) {
		t.Fatal("an all-day window must block the channel")
	}

	quota := model_guard.Rule{
		Id:       "chan-quota",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Channels: []int{7},
		When:     model_guard.When{Type: model_guard.TypeQuota, Accounts: []int{3}, UsedGte: 90, ReleaseBelow: 80},
	}
	if channelRuleBlocks(quota, time.Now()) {
		t.Fatal("a quota rule without a firing snapshot must not block")
	}
	quotaGuardMu.Lock()
	quotaGuardState[quota.Id] = quotaGuardEntry{Firing: true, Used: 95, At: time.Now().Unix()}
	quotaGuardMu.Unlock()
	if !channelRuleBlocks(quota, time.Now()) {
		t.Fatal("a firing quota rule must block the channel")
	}
}

// 渠道规则不参与模型拦截：同一个名字写在渠道规则里也不该把模型请求挡掉。
func TestChannelRulesDoNotBlockModels(t *testing.T) {
	ResetModelGuardStateForTest()
	t.Cleanup(func() { model_guard.SetRulesForTest(nil) })
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:       "chan-only",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Models:   []string{"GLM-5.3"},
		Channels: []int{7},
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{0, 1, 2, 3, 4, 5, 6},
			From: "00:00",
			To:   "23:59",
		},
	}})
	if hit, blocked := CheckModelGuard("GLM-5.3"); blocked {
		t.Fatalf("channel rules must not block the model: %+v", hit)
	}
}
