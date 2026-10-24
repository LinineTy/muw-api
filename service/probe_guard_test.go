// @muw-owned
package service

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"

	"github.com/gin-gonic/gin"

	"github.com/QuantumNous/new-api/setting/operation_setting"
)

func TestNormalizeProbeText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  Ping  ", "ping"},
		{"hi\n", "hi"},
		{"Reply  with\texactly: OK", "reply with exactly: ok"},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := NormalizeProbeText(c.in); got != c.want {
			t.Fatalf("NormalizeProbeText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestProbeTextHashStable(t *testing.T) {
	a := probeTextHash(NormalizeProbeText(" Ping "))
	b := probeTextHash(NormalizeProbeText("ping"))
	if a != b {
		t.Fatalf("归一化后应得同一哈希：%s vs %s", a, b)
	}
	if a == probeTextHash("pong") {
		t.Fatal("不同话术不该撞哈希")
	}
	if len(a) != 32 {
		t.Fatalf("哈希长度应为 32，实际 %d", len(a))
	}
}

// 跨 8 个模型（默认阈值）才命中；命中即清窗。
func TestProbeGuardObserveHitsAfterDistinctModels(t *testing.T) {
	ResetProbeGuardStateForTest()
	key := "1|hash"
	now := int64(1_700_000_000)
	for i := 0; i < 7; i++ {
		if hit, _, _, _ := probeGuardObserve(key, fmt.Sprintf("m%d", i), now, 1800, 8); hit {
			t.Fatalf("第 %d 个模型就命中（阈值 8）", i+1)
		}
	}
	hit, models, count, start := probeGuardObserve(key, "m7", now, 1800, 8)
	if !hit {
		t.Fatal("第 8 个模型应命中")
	}
	if len(models) != 8 || count != 8 || start != now {
		t.Fatalf("命中数据不对：models=%d count=%d start=%d", len(models), count, start)
	}
	if hit, _, _, _ := probeGuardObserve(key, "m0", now, 1800, 8); hit {
		t.Fatal("命中后窗口应清空，不该立刻再命中")
	}
}

// 同一个模型刷再多也不命中 —— 这是"翻译/agent 单模型高频"不被误判的根本原因。
func TestProbeGuardObserveSameModelNeverHits(t *testing.T) {
	ResetProbeGuardStateForTest()
	for i := 0; i < 200; i++ {
		if hit, _, _, _ := probeGuardObserve("2|hash", "MiniMax-M3", 1000, 1800, 8); hit {
			t.Fatal("同一模型重复不应命中")
		}
	}
}

// 窗口过期后重新计数（老窗口不参与累计）。
func TestProbeGuardObserveWindowExpiry(t *testing.T) {
	ResetProbeGuardStateForTest()
	for i := 0; i < 7; i++ {
		probeGuardObserve("3|hash", fmt.Sprintf("m%d", i), 1000, 1800, 8)
	}
	if hit, _, _, _ := probeGuardObserve("3|hash", "m7", 1000+1801, 1800, 8); hit {
		t.Fatal("窗口过期后不应继续累计")
	}
}

func TestProbeGuardModeAllowed(t *testing.T) {
	chat := &relaycommon.RelayInfo{RelayMode: relayconstant.RelayModeChatCompletions}
	if !probeGuardModeAllowed(chat) {
		t.Fatal("对话模式应参与判定")
	}
	image := &relaycommon.RelayInfo{RelayMode: relayconstant.RelayModeImagesGenerations}
	if probeGuardModeAllowed(image) {
		t.Fatal("图片模式没有'话术'，不应参与判定")
	}
}

// 长文本（翻译、agent 系统提示词）不进窗口：判据只针对"极短话术"。
func TestProbeGuardInspectSkipsLongPrompt(t *testing.T) {
	ResetProbeGuardStateForTest()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeChatCompletions,
		UserId:          42,
		OriginModelName: "m",
	}
	ProbeGuardInspect(c, info, strings.Repeat("你是一个严谨的助手，只依据提供的数据。", 10))
	if len(probeGuardState.wins) != 0 {
		t.Fatal("长文本不应进入滑动窗口")
	}
	// 极短话术应当进窗口
	ProbeGuardInspect(c, info, " Ping ")
	if len(probeGuardState.wins) != 1 {
		t.Fatalf("极短话术应进入窗口，实际窗口数 %d", len(probeGuardState.wins))
	}
}

// 默认阈值必须能抓住"一轮打 4 个模型"的探活（2026-10 那对同主机双号就是这个形状），
// 同时保留"同一话术 ≤32 字"这条精度闸门。
func TestProbeGuardDefaultThresholdCatchesFourModelSweep(t *testing.T) {
	ResetProbeGuardStateForTest()
	setting := operation_setting.GetProbeGuardSetting()
	if got := setting.EffectiveMinModels(); got != 4 {
		t.Fatalf("默认 min_models 应为 4，实际 %d", got)
	}
	if got := setting.EffectiveMaxPromptChars(); got != 32 {
		t.Fatalf("默认 max_prompt_chars 应为 32，实际 %d", got)
	}
	key := "default-threshold|hash"
	now := int64(1_700_000_000)
	window := int64(setting.EffectiveWindowMinutes()) * 60
	threshold := setting.EffectiveMinModels()
	for i := 0; i < threshold-1; i++ {
		if hit, _, _, _ := probeGuardObserve(key, fmt.Sprintf("m%d", i), now, window, threshold); hit {
			t.Fatalf("第 %d 个模型就命中（阈值 %d）", i+1, threshold)
		}
	}
	if hit, models, count, _ := probeGuardObserve(key, fmt.Sprintf("m%d", threshold-1), now, window, threshold); !hit {
		t.Fatalf("第 %d 个模型应命中", threshold)
	} else if len(models) != threshold || count != threshold {
		t.Fatalf("命中数据不对：models=%d count=%d", len(models), count)
	}
}
