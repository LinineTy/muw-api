// @muw-owned
package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/model_guard"
)

// 余量规则只让「点名的账户 × 点名的模型」在点名的渠道上被跳过：
// 同账户的其它模型、同模型的其它账户、别的渠道都不受影响；没命中时不跳。
func TestModelGuardSkipsAccountScope(t *testing.T) {
	ResetModelGuardStateForTest()
	t.Cleanup(func() {
		model_guard.SetRulesForTest(nil)
		ResetModelGuardStateForTest()
	})

	rule := model_guard.Rule{
		Id:       "glm-70",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Models:   []string{"GLM-5.3"},
		Channels: []int{7},
		When: model_guard.When{
			Type:         model_guard.TypeQuota,
			Accounts:     []int{3},
			UsedGte:      70,
			ReleaseBelow: 60,
		},
	}
	model_guard.SetRulesForTest([]model_guard.Rule{rule})

	if ModelGuardSkipsAccount(7, 3, "GLM-5.3") {
		t.Fatal("规则没命中时不该跳过账户")
	}

	quotaGuardMu.Lock()
	quotaGuardState[rule.Id] = quotaGuardEntry{Firing: true, Used: 72, At: time.Now().Unix()}
	quotaGuardMu.Unlock()

	if !ModelGuardSkipsAccount(7, 3, "GLM-5.3") {
		t.Fatal("命中后点名的账户要在这个模型上被跳过")
	}
	if ModelGuardSkipsAccount(7, 3, "GLM-5.3-flash") {
		t.Fatal("同一账户的其它模型不受影响")
	}
	if ModelGuardSkipsAccount(7, 4, "GLM-5.3") {
		t.Fatal("同渠道上别的账户不受影响")
	}
	if ModelGuardSkipsAccount(8, 3, "GLM-5.3") {
		t.Fatal("规则没点名的渠道不受影响")
	}
}

// 模型目标的余量规则走请求前的 503，不参与账户跳过。
func TestModelGuardSkipsAccountIgnoresModelRules(t *testing.T) {
	ResetModelGuardStateForTest()
	t.Cleanup(func() {
		model_guard.SetRulesForTest(nil)
		ResetModelGuardStateForTest()
	})

	rule := model_guard.Rule{
		Id:      "model-quota",
		Enabled: true,
		Target:  model_guard.TargetModel,
		Models:  []string{"GLM-5.3"},
		When: model_guard.When{
			Type:         model_guard.TypeQuota,
			Accounts:     []int{3},
			UsedGte:      70,
			ReleaseBelow: 60,
		},
	}
	model_guard.SetRulesForTest([]model_guard.Rule{rule})
	quotaGuardMu.Lock()
	quotaGuardState[rule.Id] = quotaGuardEntry{Firing: true, Used: 90, At: time.Now().Unix()}
	quotaGuardMu.Unlock()

	if ModelGuardSkipsAccount(7, 3, "GLM-5.3") {
		t.Fatal("模型目标的规则不该在选路层跳过账户")
	}
}
