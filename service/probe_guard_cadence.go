// @muw-owned
package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/bytedance/gopkg/util/gopool"
)

// 测活检测的第二条判据：**行为节律**。
//
// 话术扫描（service/probe_guard.go）只看一个形状：同一句极短话术在窗口内跨多个模型。
// 它漏掉的是另一类实打实的探活：**单模型 + 极少数话术 + 机器节律**（实测有人连续 13
// 小时每 ~6 分钟发一次、只轮换 10 条编程题、全部非流式、输出被 max_tokens 截断）。
// 这类请求单看每一条都完全正常，只能从"跨请求的时间形状"上认。
//
// 判据（全部满足才算命中，默认只打标）：
//   - 连续活跃 ≥ CadenceMinSpanMinutes（默认 180 分钟）
//   - 期间任意两次相邻请求的间隔 ≤ CadenceMaxGapMinutes（默认 15 分钟；人一定会离席）
//   - 请求数 ≥ CadenceMinRequests（默认 20）
//   - 去重话术数 ≤ CadenceMaxDistinctPrompts（默认 12）
//   - 用到模型数 ≤ CadenceMaxModels（默认 2）
//   - 再加分项（≥2 分才落表）：超长连续、非流式占比高、请求量大、话术池极小、单模型
//
// 实现约束与话术扫描一致：状态只在进程内存（生产单实例、无 Redis）、懒清理、
// 只做常数级记账，不落库、不阻塞 relay 热路径；命中后异步写表。
type cadenceWindow struct {
	first     int64
	last      int64
	count     int
	maxGap    int64
	nonStream int
	models    map[string]struct{}
	hashes    map[string]struct{}
	samples   []string
	intervals []int64 // 最近的相邻间隔（只留尾部，算中位数用）
	sealed    bool    // 话术池已超追踪上限（视为"话术多样"）
}

type cadenceStore struct {
	mu   sync.Mutex
	wins map[int]*cadenceWindow
	ops  int
}

var cadenceGuardState = &cadenceStore{wins: map[int]*cadenceWindow{}}

const (
	// 话术哈希集合上限：超过即判定"话术多样"，不再参与"话术池小"这条判据。
	cadenceMaxTrackedPrompts = 64
	cadenceIntervalRingSize  = 64
	cadenceMaxSamples        = 2
	cadenceSampleRunes       = 120
)

// CadenceEvidence 是落进 probe_flags.evidence 的证据摘要（JSON）。列给人看，
// 让复核的人不必回头翻对话留存和时间戳就知道"凭什么判它"。
type CadenceEvidence struct {
	SpanMinutes      int      `json:"span_minutes"`
	Requests         int      `json:"requests"`
	MedianInterval   int      `json:"median_interval_seconds"`
	MaxGapSeconds    int      `json:"max_gap_seconds"`
	DistinctPrompts  int      `json:"distinct_prompts"`
	DistinctModels   int      `json:"distinct_models"`
	Models           []string `json:"models"`
	NonStreamPercent int      `json:"non_stream_percent"`
	Samples          []string `json:"samples"`
}

// ProbeGuardObserveCadence 请求进入时调用一次（与话术扫描同一挂点）。
// 命中才异步落表；返回的 evidence 仅用于日志/测试。
func ProbeGuardObserveCadence(userId int, tokenName string, modelName string, promptHash string, sample string, isStream bool) {
	if userId <= 0 {
		return
	}
	hit, ev := cadenceGuardObserve(userId, modelName, promptHash, sample, isStream, time.Now().Unix())
	if !hit || ev == nil {
		return
	}
	score := cadenceScore(ev)
	start := time.Now().Unix() - int64(ev.SpanMinutes)*60
	end := time.Now().Unix()
	gopool.Go(func() {
		recordCadenceHit(userId, tokenName, ev, score, start, end)
	})
}

// cadenceGuardObserve 纯内存记账 + 判定。返回 (是否命中, 证据)。
func cadenceGuardObserve(userId int, modelName string, promptHash string, sample string, isStream bool, now int64) (bool, *CadenceEvidence) {
	setting := operation_setting.GetProbeGuardSetting()
	if setting == nil || !setting.Enabled || !setting.CadenceEnabled {
		return false, nil
	}
	maxGap := int64(setting.EffectiveCadenceMaxGapMinutes()) * 60

	cadenceGuardState.mu.Lock()
	defer cadenceGuardState.mu.Unlock()

	w := cadenceGuardState.wins[userId]
	// 离席即换窗：间隔超过阈值说明这一段连续活跃结束了（人一定会走开）。
	if w == nil || now-w.last > maxGap {
		w = &cadenceWindow{
			first:  now,
			models: map[string]struct{}{},
			hashes: map[string]struct{}{},
		}
		cadenceGuardState.wins[userId] = w
	}

	prev := w.last
	w.last = now
	w.count++
	if prev > 0 && now > prev {
		gap := now - prev
		if gap > w.maxGap {
			w.maxGap = gap
		}
		w.intervals = append(w.intervals, gap)
		if len(w.intervals) > cadenceIntervalRingSize {
			w.intervals = w.intervals[len(w.intervals)-cadenceIntervalRingSize:]
		}
	}
	if modelName != "" {
		w.models[modelName] = struct{}{}
	}
	if promptHash != "" && !w.sealed {
		w.hashes[promptHash] = struct{}{}
		if len(w.hashes) > cadenceMaxTrackedPrompts {
			w.sealed = true
		}
	}
	if !isStream {
		w.nonStream++
	}
	if sample != "" && len(w.samples) < cadenceMaxSamples {
		dup := false
		for _, s := range w.samples {
			if s == sample {
				dup = true
				break
			}
		}
		if !dup {
			w.samples = append(w.samples, truncateProbeText(sample, cadenceSampleRunes))
		}
	}

	// 懒清理：闲置超过一个"离席阈值"的窗口下次请求反正要重置，直接丢掉。
	cadenceGuardState.ops++
	if cadenceGuardState.ops%256 == 0 {
		for k, v := range cadenceGuardState.wins {
			if now-v.last > maxGap {
				delete(cadenceGuardState.wins, k)
			}
		}
	}

	ev := cadenceEvaluate(w, now, setting)
	if ev == nil {
		return false, nil
	}
	delete(cadenceGuardState.wins, userId)
	return true, ev
}

// cadenceEvaluate 硬判据全部满足、且加分项 ≥2 分时返回证据，否则 nil。
func cadenceEvaluate(w *cadenceWindow, now int64, s *operation_setting.ProbeGuardSetting) *CadenceEvidence {
	spanSeconds := now - w.first
	if spanSeconds < int64(s.EffectiveCadenceMinSpanMinutes())*60 {
		return nil
	}
	if w.count < s.EffectiveCadenceMinRequests() {
		return nil
	}
	if w.maxGap > int64(s.EffectiveCadenceMaxGapMinutes())*60 {
		return nil
	}
	if w.sealed || len(w.hashes) > s.EffectiveCadenceMaxDistinctPrompts() {
		return nil
	}
	if len(w.models) > s.EffectiveCadenceMaxModels() {
		return nil
	}

	ev := &CadenceEvidence{
		SpanMinutes:     int(spanSeconds / 60),
		Requests:        w.count,
		MaxGapSeconds:   int(w.maxGap),
		DistinctPrompts: len(w.hashes),
		DistinctModels:  len(w.models),
		Samples:         append([]string(nil), w.samples...),
	}
	if w.count > 0 {
		ev.NonStreamPercent = w.nonStream * 100 / w.count
	}
	ev.MedianInterval = medianInterval(w.intervals)
	for m := range w.models {
		ev.Models = append(ev.Models, m)
	}
	sort.Strings(ev.Models)

	if cadenceScore(ev) < 2 {
		return nil
	}
	return ev
}

// cadenceScore 加分项（0~5）：越长、越不像人、话术越少，分越高。
func cadenceScore(ev *CadenceEvidence) int {
	if ev == nil {
		return 0
	}
	score := 0
	if ev.SpanMinutes >= 360 {
		score++
	}
	if ev.NonStreamPercent >= 80 {
		score++
	}
	if ev.Requests >= 50 {
		score++
	}
	if ev.DistinctPrompts <= 4 {
		score++
	}
	if ev.DistinctModels == 1 {
		score++
	}
	return score
}

func medianInterval(intervals []int64) int {
	if len(intervals) == 0 {
		return 0
	}
	sorted := append([]int64(nil), intervals...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return int(sorted[mid])
	}
	return int((sorted[mid-1] + sorted[mid]) / 2)
}

// recordCadenceHit 命中落表（+ 可选通知/处置）。异步执行，失败只记日志。
func recordCadenceHit(userId int, tokenName string, ev *CadenceEvidence, score int, winStart int64, winEnd int64) {
	setting := operation_setting.GetProbeGuardSetting()
	if setting == nil {
		return
	}
	cooldown := int64(setting.EffectiveCooldownMinutes()) * 60
	if recent, err := model.CountRecentProbeFlagsByKind(userId, model.ProbeFlagKindCadence, winEnd-cooldown); err == nil && recent > 0 {
		return // 冷却期内不重复落表
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		common.SysLog("failed to marshal cadence evidence: " + err.Error())
		return
	}
	flag := &model.ProbeFlag{
		UserId:         userId,
		Username:       probeGuardUsername(userId),
		TokenName:      tokenName,
		PromptSample:   truncateProbeText(strings.Join(ev.Samples, " | "), 255),
		Models:         truncateProbeText(strings.Join(ev.Models, ","), 512),
		DistinctModels: ev.DistinctModels,
		RequestCount:   ev.Requests,
		WindowStart:    winStart,
		WindowEnd:      winEnd,
		Score:          score,
		Kind:           model.ProbeFlagKindCadence,
		Evidence:       truncateProbeText(string(raw), 2000),
	}
	if err := model.InsertProbeFlag(flag); err != nil {
		common.SysLog("failed to insert cadence probe flag: " + err.Error())
		return
	}
	summary := cadenceSummary(userId, ev)
	if setting.NotifyRoot {
		NotifyRootUser("probe_guard", "测活检测命中（行为节律）", summary)
	}
	if setting.Action == "disable" {
		reason := fmt.Sprintf("测活封禁：%s。违反《服务协议》使用规范「禁止测活/压测/刷量」。", summary)
		if err := model.DisableUserByProbeGuard(userId, truncateProbeText(reason, 255)); err != nil {
			common.SysLog("failed to disable cadence probe user: " + err.Error())
		}
	}
}

// cadenceSummary 一句话说清"凭什么"：连续多久、多少请求、几条话术、几个模型、流式比例。
func cadenceSummary(userId int, ev *CadenceEvidence) string {
	if ev == nil {
		return fmt.Sprintf("用户 #%d 命中行为节律判据", userId)
	}
	return fmt.Sprintf("用户 #%d 连续 %d 分钟按固定节律发出 %d 次请求（间隔中位 %d 秒、最长 %d 秒；%d 个模型、仅 %d 条不同话术、非流式 %d%%）",
		userId, ev.SpanMinutes, ev.Requests, ev.MedianInterval, ev.MaxGapSeconds, ev.DistinctModels, ev.DistinctPrompts, ev.NonStreamPercent)
}

// ResetCadenceGuardStateForTest 清空内存窗口（仅测试用）。
func ResetCadenceGuardStateForTest() {
	cadenceGuardState.mu.Lock()
	defer cadenceGuardState.mu.Unlock()
	cadenceGuardState.wins = map[int]*cadenceWindow{}
	cadenceGuardState.ops = 0
}
