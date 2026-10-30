package service

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/model_guard"
)

// 时段规则：把「星期全覆盖、整天」的窗口打开，请求路径就必须拦住这个模型；
// 别的模型不受影响。
func TestCheckModelGuardTimeRule(t *testing.T) {
	ResetModelGuardStateForTest()
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:      "always",
		Enabled: true,
		Models:  []string{"GLM-5.3"},
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{0, 1, 2, 3, 4, 5, 6},
			From: "00:00",
			To:   "23:59",
		},
	}})
	t.Cleanup(func() { model_guard.SetRulesForTest(nil) })

	hit, blocked := CheckModelGuard("GLM-5.3")
	if !blocked {
		t.Fatal("the all-day window should block GLM-5.3")
	}
	if hit.RuleId != "always" || hit.UntilLabel == "" || hit.ResumeAt.IsZero() {
		t.Fatalf("unexpected hit: %+v", hit)
	}
	if _, blocked := CheckModelGuard("GLM-5.2"); blocked {
		t.Fatal("a different model must not be blocked")
	}

	// 停用规则后立刻放行
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:      "always",
		Enabled: false,
		Models:  []string{"GLM-5.3"},
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{0, 1, 2, 3, 4, 5, 6},
			From: "00:00",
			To:   "23:59",
		},
	}})
	if _, blocked := CheckModelGuard("GLM-5.3"); blocked {
		t.Fatal("a disabled rule must not block")
	}
}

// 余量规则带滞回：涨到触发线即拦，跌回释放线以下才放，中间带里保持原状态。
func TestCheckModelGuardQuotaHysteresis(t *testing.T) {
	ResetModelGuardStateForTest()
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:      "quota",
		Enabled: true,
		Models:  []string{"GLM-5.3"},
		When: model_guard.When{
			Type:         model_guard.TypeQuota,
			Accounts:     []int{42},
			UsedGte:      70,
			ReleaseBelow: 60,
		},
	}})
	t.Cleanup(func() { model_guard.SetRulesForTest(nil) })

	ctx := context.Background()

	// 65%：还没到触发线，不拦
	RecordCodingPlanUtilization(42, 65)
	RefreshModelGuardQuotaState(ctx)
	if _, blocked := CheckModelGuard("GLM-5.3"); blocked {
		t.Fatal("65% is under the trigger threshold")
	}

	// 72%：触发
	RecordCodingPlanUtilization(42, 72)
	RefreshModelGuardQuotaState(ctx)
	hit, blocked := CheckModelGuard("GLM-5.3")
	if !blocked || !hit.QuotaRule || hit.UsedPercent != 72 {
		t.Fatalf("72%% should block, got %+v blocked=%v", hit, blocked)
	}

	// 65%：仍在滞回带里，保持拦截，避免在阈值上反复横跳
	RecordCodingPlanUtilization(42, 65)
	RefreshModelGuardQuotaState(ctx)
	if _, blocked := CheckModelGuard("GLM-5.3"); !blocked {
		t.Fatal("65% is inside the hysteresis band and must stay blocked")
	}

	// 55%：回落到释放线以下，放行
	RecordCodingPlanUtilization(42, 55)
	RefreshModelGuardQuotaState(ctx)
	if _, blocked := CheckModelGuard("GLM-5.3"); blocked {
		t.Fatal("55% is below the release line and must be released")
	}
}

// 余量快照过期就不能再据它做判断：宁可放过，也不能拿半小时前的数字锁死模型。
func TestCheckModelGuardQuotaSnapshotExpires(t *testing.T) {
	ResetModelGuardStateForTest()
	t.Cleanup(func() { model_guard.SetRulesForTest(nil) })
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:      "quota",
		Enabled: true,
		Models:  []string{"GLM-5.3"},
		When: model_guard.When{
			Type:         model_guard.TypeQuota,
			Accounts:     []int{7},
			UsedGte:      70,
			ReleaseBelow: 60,
		},
	}})

	codingPlanUtilMu.Lock()
	codingPlanUtil[7] = codingPlanUtilEntry{Used: 95, At: time.Now().Add(-codingPlanUtilizationMaxAge - time.Minute)}
	codingPlanUtilMu.Unlock()

	RefreshModelGuardQuotaState(context.Background())
	if _, blocked := CheckModelGuard("GLM-5.3"); blocked {
		t.Fatal("a stale snapshot must not block the model")
	}
}
