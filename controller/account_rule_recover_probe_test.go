package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"
)

// 账户恢复探测不能只探第一条渠道：某条渠道的模型被上游下架时（400 has no provider
// supported），账户会永远等不到成功。这里钉住"依次试、任意一条通过即恢复"。
func TestProbeBoundChannelsFallsBackToNextChannel(t *testing.T) {
	account := &model.Account{Id: 38}
	members := []*model.Channel{{Id: 10}, {Id: 18}, {Id: 48}}

	var probed []int
	probe := func(_ context.Context, ch *model.Channel, userID int) (string, bool) {
		probed = append(probed, ch.Id)
		if userID != 7 {
			t.Fatalf("探测用户应是 7，实际 %d", userID)
		}
		if ch.Account == nil || ch.Account.Status != 1 {
			t.Fatalf("渠道 %d 没挂上「已启用」的账户副本", ch.Id)
		}
		if ch.Id == 10 {
			return "400 Model id : deepseek-ai/DeepSeek-V4-Flash-0731 , has no provider supported", false
		}
		return "", true
	}

	ok, failures := probeBoundChannels(context.Background(), account, members, 7, probe)
	if !ok {
		t.Fatalf("第二条渠道通过时应判恢复成功")
	}
	if len(probed) != 2 || probed[0] != 10 || probed[1] != 18 {
		t.Fatalf("应依次试 10、18 后停止，实际 %v", probed)
	}
	if len(failures) != 1 || !strings.Contains(failures[0], "channel_id=10") {
		t.Fatalf("失败原因应只记第一条渠道，实际 %v", failures)
	}
	if account.Status != 0 {
		t.Fatalf("原账户对象不该被探测改写，实际 status=%d", account.Status)
	}
}

func TestProbeBoundChannelsAllFail(t *testing.T) {
	account := &model.Account{Id: 38}
	members := []*model.Channel{{Id: 10}, {Id: 18}}

	probe := func(_ context.Context, ch *model.Channel, _ int) (string, bool) {
		return "429 no quota", false
	}

	ok, failures := probeBoundChannels(context.Background(), account, members, 1, probe)
	if ok {
		t.Fatalf("全部失败时不该判恢复")
	}
	if len(failures) != 2 {
		t.Fatalf("两条渠道的失败原因都要留下，实际 %d 条", len(failures))
	}
}

func TestProbeBoundChannelsStopsAtCap(t *testing.T) {
	account := &model.Account{Id: 38}
	members := make([]*model.Channel, 0, 20)
	for i := 1; i <= 20; i++ {
		members = append(members, &model.Channel{Id: i})
	}
	attempts := 0
	probe := func(_ context.Context, ch *model.Channel, _ int) (string, bool) {
		attempts++
		return fmt.Sprintf("boom-%d", ch.Id), false
	}

	ok, failures := probeBoundChannels(context.Background(), account, members, 1, probe)
	if ok {
		t.Fatalf("全部失败时不该判恢复")
	}
	if attempts != accountRuleRecoverMaxProbeChannels {
		t.Fatalf("每轮最多试 %d 条，实际试了 %d 条", accountRuleRecoverMaxProbeChannels, attempts)
	}
	if len(failures) != attempts {
		t.Fatalf("失败原因条数应与尝试次数一致，实际 %d vs %d", len(failures), attempts)
	}
}

// other_info 存回来的时间戳类型不固定（JSON 反序列化是 float64，内存里可能 int64/string），
// 去重判断必须都认。
func TestToUnixSeconds(t *testing.T) {
	cases := []struct {
		raw  interface{}
		want int64
		ok   bool
	}{
		{float64(1700000000), 1700000000, true},
		{int64(1700000001), 1700000001, true},
		{1700000002, 1700000002, true},
		{"1700000003", 1700000003, true},
		{" 1700000004 ", 1700000004, true},
		{"nope", 0, false},
		{nil, 0, false},
	}
	for _, c := range cases {
		got, ok := toUnixSeconds(c.raw)
		if ok != c.ok || got != c.want {
			t.Fatalf("toUnixSeconds(%v) = (%d,%v)，期望 (%d,%v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}
