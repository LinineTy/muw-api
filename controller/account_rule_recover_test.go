package controller

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// 覆盖"按账户可调探测间隔"的核心判定：到点/不到点、缺省回落到全局默认、上下限钳制。
func TestAccountProbeDue(t *testing.T) {
	now := time.Now()
	newAccount := func(intervalMin, probedAgoMin int, skipProbeAt bool) *model.Account {
		a := &model.Account{}
		if intervalMin > 0 {
			a.SetSetting(dto.ChannelSettings{ProbeIntervalMin: intervalMin})
		}
		if !skipProbeAt {
			a.SetOtherInfo(map[string]interface{}{
				"probe_at": float64(now.Add(-time.Duration(probedAgoMin) * time.Minute).Unix()),
			})
		}
		return a
	}

	cases := []struct {
		name    string
		account *model.Account
		want    bool
	}{
		{"没记过 probe_at ⇒ 立刻算到点", newAccount(0, 0, true), true},
		{"刚探过（默认 10 分钟）⇒ 不到点", newAccount(0, 1, false), false},
		{"探过 11 分钟（默认 10 分钟）⇒ 到点", newAccount(0, 11, false), true},
		{"账户配 5 分钟、探过 6 分钟 ⇒ 到点", newAccount(5, 6, false), true},
		{"账户配 5 分钟、探过 2 分钟 ⇒ 不到点", newAccount(5, 2, false), false},
		{"账户配 60 分钟、探过 11 分钟 ⇒ 不到点", newAccount(60, 11, false), false},
		{"额度型配 720 分钟、探过 60 分钟 ⇒ 不到点", newAccount(720, 60, false), false},
		{"额度型配 720 分钟、探过 800 分钟 ⇒ 到点", newAccount(720, 800, false), true},
	}
	for _, c := range cases {
		if got := accountProbeDue(c.account, now, accountRuleRecoverDefaultMin); got != c.want {
			t.Fatalf("%s：accountProbeDue=%v，期望 %v", c.name, got, c.want)
		}
	}

	if got := accountProbeIntervalMin(nil, accountRuleRecoverDefaultMin); got != accountRuleRecoverDefaultMin {
		t.Fatalf("nil 账户应回落默认，得到 %d", got)
	}
	if got := accountProbeIntervalMin(newAccount(0, 0, true), 7); got != 7 {
		t.Fatalf("未配间隔应回落传入默认 7，得到 %d", got)
	}
	if got := normalizeProbeIntervalMin(0); got != 1 {
		t.Fatalf("下限应为 1 分钟，得到 %d", got)
	}
	if got := normalizeProbeIntervalMin(999999); got != accountRuleRecoverMaxIntervalMin {
		t.Fatalf("上限应为 %d 分钟，得到 %d", accountRuleRecoverMaxIntervalMin, got)
	}
	if accountProbeDue(nil, now, 10) {
		t.Fatal("nil 账户不应算到点")
	}
}
