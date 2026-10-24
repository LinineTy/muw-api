// @muw-owned
package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

// 测活检测（判据一）：判定形态 = "同一句极短话术在滑动窗口内跨多个模型"。
// 判据二"行为节律"（长时间 + 固定间隔 + 极少数话术）在 probe_guard_cadence.go，
// 两者同一挂点、同一张 probe_flags 落表、各自冷却。
//
// 与敏感词检测的分工：敏感词看**单条请求的内容**，这里看**跨请求的形状** ——
// 实测里真正拿站当"模型可用性测试器"的人，单条请求都不违规（`ping`、`hi`、
// `Reply with exactly: OK`），只有"同一句话逐个模型打一遍"这个形状才说明问题。
//
// 实现约束（生产单实例、无 Redis）：
//   - 状态放进程内存（与 model/pow_challenge.go 的内存挑战池同一思路），懒清理；
//   - 判定只做归一化 + 哈希 + map 计数，不落库、不加锁等待（不阻塞 relay 热路径）；
//   - 命中后异步落表 + 可选通知，绝不在此处同步写库。
type probeWindow struct {
	first  int64
	models map[string]int64 // 模型 -> 首见时间
	count  int
}

type probeGuardStore struct {
	mu   sync.Mutex
	wins map[string]*probeWindow
	ops  int
}

var probeGuardState = &probeGuardStore{wins: map[string]*probeWindow{}}

// NormalizeProbeText 归一化话术：折叠空白、去首尾、转小写。
// 判据是"同一句话"，不是"内容本身"，所以换行/大小写/多余空格都不该把它拆成两条。
func NormalizeProbeText(text string) string {
	if text == "" {
		return ""
	}
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func probeTextHash(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])[:32]
}

// probeGuardModeAllowed 只对"对话类"请求生效（与对话留存同一张模式表）。
// 图片/音频/embeddings 这类没有"话术"的请求不参与判定。
func probeGuardModeAllowed(relayInfo *relaycommon.RelayInfo) bool {
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeChatCompletions,
		relayconstant.RelayModeResponses,
		relayconstant.RelayModeResponsesCompact,
		relayconstant.RelayModeGemini:
		return true
	}
	if relayInfo.GetFinalRequestRelayFormat() == types.RelayFormatClaude {
		return true
	}
	return false
}

// ProbeGuardInspect 请求进入时调用（在计费之前）。命中前不做任何副作用。
// requestText 由调用方传入"本次请求的对话文本"（复用已算好的 TokenCountMeta.CombineText）。
// ProbeGuardWanted 这次请求要不要参与测活判定（开关 / 模式 / 内部子请求这些前置条件）。
// 与 ProbeGuardInspect 开头同一份判断 —— 调用方需要"先知道要不要准备文本"时用它。
func ProbeGuardWanted(c *gin.Context, relayInfo *relaycommon.RelayInfo) bool {
	setting := operation_setting.GetProbeGuardSetting()
	if setting == nil || !setting.Enabled {
		return false
	}
	if c == nil || relayInfo == nil || relayInfo.UserId <= 0 || relayInfo.IsChannelTest {
		return false
	}
	if common.GetContextKeyBool(c, constant.ContextKeyInternalSubRequest) {
		return false // 套娃的内部子请求（风控自己调模型）不算
	}
	return probeGuardModeAllowed(relayInfo)
}

func ProbeGuardInspect(c *gin.Context, relayInfo *relaycommon.RelayInfo, requestText string) {
	setting := operation_setting.GetProbeGuardSetting()
	if setting == nil || !setting.Enabled {
		return
	}
	if !ProbeGuardWanted(c, relayInfo) {
		return
	}
	normalized := NormalizeProbeText(requestText)
	if normalized == "" {
		return
	}
	tokenName := c.GetString("token_name")
	hash := probeTextHash(normalized)

	// 判据二：行为节律（同一账号长时间 + 固定间隔 + 极少数话术，见
	// service/probe_guard_cadence.go）。它认的是"跨请求的时间形状"，与话术长短无关
	// （探活也可能用长提示词），所以放在长度过滤之前。
	ProbeGuardObserveCadence(relayInfo.UserId, tokenName, relayInfo.OriginModelName, hash, normalized, relayInfo.IsStream)

	// 判据一：只判"极短话术"——翻译/agent 系统提示词这类长文本天然被这一条挡在外面
	// （它们是结构化的小请求，但不是"同一句话逐个模型打一遍"）。
	if utf8.RuneCountInString(normalized) > setting.EffectiveMaxPromptChars() {
		return
	}

	now := time.Now().Unix()
	windowSeconds := int64(setting.EffectiveWindowMinutes()) * 60
	minModels := setting.EffectiveMinModels()
	key := fmt.Sprintf("%d|%s", relayInfo.UserId, hash)

	hit, hitModels, hitCount, winStart := probeGuardObserve(key, relayInfo.OriginModelName, now, windowSeconds, minModels)
	if !hit {
		return
	}
	gopool.Go(func() {
		recordProbeHit(relayInfo.UserId, tokenName, normalized, hash, hitModels, hitCount, winStart, now)
	})
}

// probeGuardObserve 纯内存记账：把"这次请求"记进滑动窗口，返回是否命中。
// 命中即清窗（交给冷却期决定要不要再报），窗口过期则重开。
func probeGuardObserve(key string, modelName string, now int64, windowSeconds int64, minModels int) (hit bool, models []string, count int, start int64) {
	probeGuardState.mu.Lock()
	defer probeGuardState.mu.Unlock()

	win := probeGuardState.wins[key]
	if win == nil || now-win.first > windowSeconds {
		win = &probeWindow{first: now, models: map[string]int64{}}
		probeGuardState.wins[key] = win
	}
	if _, ok := win.models[modelName]; !ok {
		win.models[modelName] = now
	}
	win.count++

	probeGuardState.ops++
	if probeGuardState.ops%256 == 0 {
		for k, v := range probeGuardState.wins {
			if now-v.first > windowSeconds {
				delete(probeGuardState.wins, k)
			}
		}
	}

	if len(win.models) < minModels {
		return false, nil, 0, 0
	}
	out := make([]string, 0, len(win.models))
	for m := range win.models {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return win.models[out[i]] < win.models[out[j]] })
	count, start = win.count, win.first
	delete(probeGuardState.wins, key)
	return true, out, count, start
}

// recordProbeHit 命中落表（+ 可选通知/处置）。异步执行，失败只记日志，不影响请求。
func recordProbeHit(userId int, tokenName string, normalized string, hash string, models []string, count int, winStart int64, winEnd int64) {
	setting := operation_setting.GetProbeGuardSetting()
	if setting == nil {
		return
	}
	cooldown := int64(setting.EffectiveCooldownMinutes()) * 60
	recent, err := model.CountRecentProbeFlags(userId, hash, winEnd-cooldown)
	if err == nil && recent > 0 {
		return // 冷却期内同一话术不重复落表
	}
	dayAgo, err := model.CountRecentProbeFlags(userId, hash, winEnd-86400)

	score := 2 // 形态本身（跨模型重复同一句话）
	if utf8.RuneCountInString(normalized) <= 16 {
		score++ // 更短 = 更明显是探测（`ping`、`hi`）
	}
	if err == nil && dayAgo > 0 {
		score++ // 24 小时内重复出现 = 惯犯
	}

	flag := &model.ProbeFlag{
		UserId:         userId,
		Username:       probeGuardUsername(userId),
		TokenName:      tokenName,
		PromptHash:     hash,
		PromptSample:   truncateProbeText(normalized, 255),
		Models:         truncateProbeText(strings.Join(models, ","), 512),
		DistinctModels: len(models),
		RequestCount:   count,
		WindowStart:    winStart,
		WindowEnd:      winEnd,
		Score:          score,
	}
	if err := model.InsertProbeFlag(flag); err != nil {
		common.SysLog("failed to insert probe flag: " + err.Error())
		return
	}
	summary := fmt.Sprintf("用户 #%d 在 %d 分钟内用同一句话术跨 %d 个模型发出 %d 次请求（样本：%s）",
		userId, (winEnd-winStart)/60, len(models), count, truncateProbeText(normalized, 60))
	if setting.NotifyRoot {
		NotifyRootUser("probe_guard", "测活检测命中", summary)
	}
	if setting.Action == "disable" {
		reason := fmt.Sprintf("测活封禁：%s。违反《服务协议》使用规范「禁止测活/压测/刷量」。", summary)
		if err := model.DisableUserByProbeGuard(userId, truncateProbeText(reason, 255)); err != nil {
			common.SysLog("failed to disable probe guard user: " + err.Error())
		}
	}
}

func probeGuardUsername(userId int) string {
	user, err := model.GetUserById(userId, false)
	if err != nil || user == nil {
		return ""
	}
	return user.Username
}

// truncateProbeText 按 rune 边界截断（多字节字符被切断会产生非法 UTF-8，文本列会拒绝）。
func truncateProbeText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// ResetProbeGuardStateForTest 清空内存窗口（仅测试用）。
func ResetProbeGuardStateForTest() {
	probeGuardState.mu.Lock()
	defer probeGuardState.mu.Unlock()
	probeGuardState.wins = map[string]*probeWindow{}
	probeGuardState.ops = 0
}
