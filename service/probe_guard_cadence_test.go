// @muw-owned
package service

import (
	"fmt"
	"testing"
)

// feed 按固定间隔喂 n 次请求，模型/话术从给定集合里轮换。
func feedCadence(userId int, start int64, n int, step int64, models []string, prompts []string, stream bool) (bool, *CadenceEvidence) {
	ResetCadenceGuardStateForTest()
	now := start
	for i := 0; i < n; i++ {
		model := models[i%len(models)]
		prompt := prompts[i%len(prompts)]
		// 命中后窗口会被清掉、后续请求会开新窗 —— 所以只认第一次命中。
		if h, e := cadenceGuardObserve(userId, model, fmt.Sprintf("hash-%s", prompt), "sample "+prompt, stream, now); h {
			return true, e
		}
		now += step
	}
	return false, nil
}

// 典型形态：25 次请求、每 10 分钟一次（跨度 240 分钟）、单模型、10 条轮换话术、全非流式。
func TestCadenceHitsMachineLoop(t *testing.T) {
	prompts := []string{"q1", "q2", "q3", "q4", "q5", "q6", "q7", "q8", "q9", "q10"}
	hit, ev := feedCadence(9001, 1_700_000_000, 25, 600, []string{"DeepSeek-V4.1-Flash"}, prompts, false)
	if !hit || ev == nil {
		t.Fatalf("expected hit, got hit=%v ev=%+v", hit, ev)
	}
	// 第 20 次请求时跨度 190 分钟 ⇒ 刚过 180 分钟门槛就命中，不该等到第 25 次。
	if ev.Requests != 20 || ev.DistinctModels != 1 || ev.DistinctPrompts != 10 {
		t.Fatalf("unexpected evidence: %+v", ev)
	}
	if ev.SpanMinutes < 180 || ev.MedianInterval != 600 || ev.MaxGapSeconds != 600 || ev.NonStreamPercent != 100 {
		t.Fatalf("unexpected evidence numbers: %+v", ev)
	}
	if len(ev.Models) != 1 || ev.Models[0] != "DeepSeek-V4.1-Flash" {
		t.Fatalf("unexpected models: %+v", ev.Models)
	}
	if cadenceScore(ev) < 2 {
		t.Fatalf("score should reach the threshold: %d", cadenceScore(ev))
	}
}

// 人一定会离席：中间隔了 20 分钟就换窗，之前的连击不算数。
func TestCadenceGapResetsWindow(t *testing.T) {
	prompts := []string{"q1", "q2", "q3"}
	hit, ev := feedCadence(9002, 1_700_000_000, 12, 600, []string{"m"}, prompts, false)
	if hit || ev != nil {
		t.Fatalf("12 次只跨 110 分钟，不该命中: hit=%v ev=%+v", hit, ev)
	}
	// 再补 12 次，但与上一段隔了 20 分钟 ⇒ 窗口重开，累计跨度仍不足，不该命中。
	hit, ev = cadenceGuardObserve(9002, "m", "hash-q1", "sample q1", false, 1_700_000_000+11*600+1200)
	if hit || ev != nil {
		t.Fatalf("离席后应换窗: hit=%v ev=%+v", hit, ev)
	}
}

// 话术池大 = 真人在干活，不是探活。
func TestCadenceIgnoresDiversePrompts(t *testing.T) {
	prompts := make([]string, 20)
	for i := range prompts {
		prompts[i] = fmt.Sprintf("q%d", i)
	}
	hit, ev := feedCadence(9003, 1_700_000_000, 30, 600, []string{"m"}, prompts, false)
	if hit || ev != nil {
		t.Fatalf("20 条不同话术不该命中: hit=%v ev=%+v", hit, ev)
	}
}

// 流式 + 短跨度 + 请求量小：只够 1 分，不落表（避免把正常长会话当探活）。
func TestCadenceLowScoreDoesNotHit(t *testing.T) {
	prompts := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
	hit, ev := feedCadence(9004, 1_700_000_000, 14, 900, []string{"m"}, prompts, true)
	if hit || ev != nil {
		t.Fatalf("分数不足不该命中: hit=%v ev=%+v", hit, ev)
	}
}

// 多模型：超过 CadenceMaxModels 就是"挑模型"的另一种形状，交给话术扫描，不在这里判。
func TestCadenceSkipsManyModels(t *testing.T) {
	prompts := []string{"q1", "q2"}
	hit, ev := feedCadence(9005, 1_700_000_000, 30, 600, []string{"m1", "m2", "m3"}, prompts, false)
	if hit || ev != nil {
		t.Fatalf("3 个模型不该由节律判据命中: hit=%v ev=%+v", hit, ev)
	}
}

// medianInterval 单独验一下偶数/奇数与空集。
func TestMedianInterval(t *testing.T) {
	if got := medianInterval(nil); got != 0 {
		t.Fatalf("empty median = %d", got)
	}
	if got := medianInterval([]int64{300, 100, 200}); got != 200 {
		t.Fatalf("odd median = %d", got)
	}
	if got := medianInterval([]int64{400, 100, 300, 200}); got != 250 {
		t.Fatalf("even median = %d", got)
	}
}
