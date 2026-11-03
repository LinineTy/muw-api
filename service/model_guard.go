// @muw-owned
// 模型自动禁用的运行时：把「规则配置」和「此刻能不能服务」连起来。
//
// 两层：
//  1. 时段规则是纯计算——每次请求现算，命中立刻拦，不需要定时任务；
//  2. 余量规则要看编码套餐的已用百分比，由编码套餐任务每 30 秒算一次写进状态表，
//     请求路径只读状态，不打外部接口、不查库。
//
// 没有数据的规则不会开始拦（进程刚启动、规则刚加、余量一直取不到，都算没有数据）。
// 但「已经命中」的余量规则只认新数据解除：快照过期或缺数据时保持上一条决策，
// 绝不拿缺失的数据翻转状态 —— 代价是套餐接口长期取不到余量时，被拦的模型会一直拦着。
package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/model_guard"
)

// GuardHit 描述一次「这次请求被自动禁用规则拦下」。
type GuardHit struct {
	RuleId string
	Model  string
	// UntilLabel 时段规则：窗口结束时刻（已按规则时区格式化）；余量规则为空。
	UntilLabel string
	// UsedPercent 余量规则命中时的已用百分比（各绑定账户取最大）。
	UsedPercent float64
	// QuotaRule 标记这条命中来自余量规则（决定文案与 Retry-After 是否有意义）。
	QuotaRule bool
	// ResumeAt 时段规则窗口结束的绝对时刻，用来给 Retry-After。
	ResumeAt time.Time
}

// Message 按调用方语言渲染提示。文案里带上模型名与「几点恢复」，
// 避免用户只看到一句「暂不可用」不知道该等多久。
func (h GuardHit) Message(lang string) string {
	if h.QuotaRule {
		return i18n.Translate(lang, i18n.MsgRelayErrorModelUnavailableQuota, map[string]any{
			"Model":   h.Model,
			"Percent": fmt.Sprintf("%.0f", h.UsedPercent),
		})
	}
	if h.UntilLabel != "" {
		return i18n.Translate(lang, i18n.MsgRelayErrorModelUnavailableUntil, map[string]any{
			"Model": h.Model,
			"Until": h.UntilLabel,
		})
	}
	return i18n.Translate(lang, i18n.MsgRelayErrorModelUnavailable, map[string]any{"Model": h.Model})
}

// CheckModelGuard 判断该模型此刻是否被自动禁用规则拦下。命中返回第一条生效的规则。
func CheckModelGuard(modelName string) (GuardHit, bool) {
	rules := model_guard.RulesFor(modelName)
	if len(rules) == 0 {
		return GuardHit{}, false
	}
	now := time.Now()
	for _, rule := range rules {
		switch rule.When.Type {
		case model_guard.TypeTime:
			matched, end := rule.CoversNow(now)
			if !matched {
				continue
			}
			return GuardHit{
				RuleId:     rule.Id,
				Model:      modelName,
				ResumeAt:   end,
				UntilLabel: formatGuardTime(end, rule.When),
			}, true
		case model_guard.TypeQuota:
			entry, ok := loadQuotaGuardState(rule.Id)
			if !ok || !entry.Firing {
				continue
			}
			return GuardHit{RuleId: rule.Id, Model: modelName, QuotaRule: true, UsedPercent: entry.Used}, true
		}
	}
	return GuardHit{}, false
}

// formatGuardTime 把窗口结束时刻按规则时区写成人能读的样子；跨天时带上日期，
// 否则只看「09:00」会让人误以为是今天上午。
func formatGuardTime(at time.Time, when model_guard.When) string {
	name := when.TimezoneName()
	loc, err := time.LoadLocation(name)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	local := at.In(loc)
	now := time.Now().In(loc)
	label := local.Format("15:04")
	if local.YearDay() != now.YearDay() || local.Year() != now.Year() {
		label = local.Format("01-02 15:04")
	}
	return label + " (" + name + ")"
}

// ---------------------------------------------------------------------------
// 余量规则状态（由编码套餐任务刷新）
// ---------------------------------------------------------------------------

type quotaGuardEntry struct {
	Firing bool
	Used   float64
	At     int64
	// FiredAt 本轮开始命中的时刻（unix）：人工启用晚于它就不再按回。
	FiredAt int64
}

var (
	quotaGuardMu    sync.RWMutex
	quotaGuardState = map[string]quotaGuardEntry{}
	quotaGuardSeen  = map[string]bool{} // 上一次的命中状态，只在翻转时写日志
)

func loadQuotaGuardState(ruleId string) (quotaGuardEntry, bool) {
	quotaGuardMu.RLock()
	defer quotaGuardMu.RUnlock()
	entry, ok := quotaGuardState[ruleId]
	return entry, ok
}

// quotaRuleFiredAt 本轮开始命中的时刻（unix）；没见过命中返回 0。
func quotaRuleFiredAt(ruleId string) int64 {
	quotaGuardMu.RLock()
	defer quotaGuardMu.RUnlock()
	if entry, ok := quotaGuardState[ruleId]; ok {
		return entry.FiredAt
	}
	return 0
}

// RefreshModelGuardQuotaState 按最新余量快照重算所有余量规则是否命中。
// 由编码套餐自动控制任务每轮调用（也从进程启动时调一次，避免要等满一个轮询周期）。
func RefreshModelGuardQuotaState(ctx context.Context) {
	rules := model_guard.QuotaRules()
	if len(rules) == 0 {
		quotaGuardMu.Lock()
		quotaGuardState = map[string]quotaGuardEntry{}
		quotaGuardSeen = map[string]bool{}
		quotaGuardMu.Unlock()
		return
	}

	models := make([]string, 0, len(rules))
	for _, rule := range rules {
		models = append(models, rule.Models...)
	}
	mapping := servingAccountsForModels(models)

	quotaGuardMu.Lock()
	defer quotaGuardMu.Unlock()
	if quotaGuardState == nil {
		quotaGuardState = map[string]quotaGuardEntry{}
	}
	for _, rule := range rules {
		accounts := rule.When.Accounts
		if len(accounts) == 0 {
			accounts = accountsForModels(mapping, rule.Models)
		}
		if len(accounts) == 0 {
			delete(quotaGuardState, rule.Id)
			continue
		}
		best := -1.0
		for _, accountId := range accounts {
			if used, ok := codingPlanUtilization(accountId); ok && used > best {
				best = used
			}
		}
		if best < 0 {
			// 这一轮没拿到可信余量：保持上一条决策，绝不基于缺失数据翻状态。
			// 已经拦下的规则因此会一直拦着，直到重新读到低于释放线的真实余量。
			continue
		}
		firing := best >= rule.When.UsedGte
		previous, hadPrevious := quotaGuardState[rule.Id]
		if hadPrevious && previous.Firing {
			// 已经拦下了：要回落到释放线以下才解除（滞回），避免在阈值上下反复
			firing = best >= rule.When.ReleaseBelow
		}
		nowUnix := time.Now().Unix()
		entry := quotaGuardEntry{Firing: firing, Used: best, At: nowUnix}
		switch {
		case firing && (!hadPrevious || !previous.Firing):
			entry.FiredAt = nowUnix
		case hadPrevious:
			entry.FiredAt = previous.FiredAt
		}
		quotaGuardState[rule.Id] = entry
		if previous, seen := quotaGuardSeen[rule.Id]; !seen || previous != firing {
			quotaGuardSeen[rule.Id] = firing
			state := "released"
			if firing {
				state = "blocked"
			}
			target := "models " + strings.Join(rule.Models, ",")
			if rule.IsChannelRule() {
				target = fmt.Sprintf("channels %v", rule.Channels)
			}
			common.SysLog(common.LogText(
				"model guard: rule %s %s (used %.1f%%, accounts %v, %s)",
				rule.Id, state, best, accounts, target))
		}
	}
}

// ModelGuardSkipsAccount 余量规则是否让这个账户暂时不服务这个模型。
//
// 只认「渠道目标 + 余量条件」的规则：它们点名账户与模型，命中时不该把整条渠道停掉
// （那样会连坐同一渠道上还有额度的其它账户），而是在选路时跳过这个账户的这些模型。
// 请求路径只读内存，命中状态由编码套餐任务每轮刷新。
func ModelGuardSkipsAccount(channelId, accountId int, modelName string) bool {
	if accountId <= 0 || strings.TrimSpace(modelName) == "" {
		return false
	}
	for _, rule := range model_guard.QuotaRules() {
		if !rule.IsChannelRule() || !rule.CoversChannel(channelId) || !rule.CoversModel(modelName) {
			continue
		}
		named := false
		for _, id := range rule.When.Accounts {
			if id == accountId {
				named = true
				break
			}
		}
		if !named {
			continue
		}
		if entry, ok := loadQuotaGuardState(rule.Id); ok && entry.Firing {
			return true
		}
	}
	return false
}

// ModelGuardAccountIds 余量规则涉及的账户（显式点名的 + 规则模型正在服务的），
// 供编码套餐任务决定「这一轮要查哪些账户的余量」。没开自动启停的账户也要查，
// 否则余量规则永远拿不到数据。
func ModelGuardAccountIds() []int {
	rules := model_guard.QuotaRules()
	if len(rules) == 0 {
		return nil
	}
	seen := map[int]bool{}
	out := make([]int, 0, len(rules))
	push := func(id int) {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	needAuto := make([]string, 0, len(rules))
	for _, rule := range rules {
		for _, id := range rule.When.Accounts {
			push(id)
		}
		if len(rule.When.Accounts) == 0 {
			needAuto = append(needAuto, rule.Models...)
		}
	}
	if len(needAuto) > 0 {
		mapping := servingAccountsForModels(needAuto)
		for _, id := range accountsForModels(mapping, needAuto) {
			push(id)
		}
	}
	sort.Ints(out)
	return out
}

func accountsForModels(mapping map[string][]int, models []string) []int {
	seen := map[int]bool{}
	out := make([]int, 0, 4)
	for _, name := range models {
		for _, accountId := range mapping[strings.TrimSpace(name)] {
			if seen[accountId] {
				continue
			}
			seen[accountId] = true
			out = append(out, accountId)
		}
	}
	sort.Ints(out)
	return out
}

// ---------------------------------------------------------------------------
// 模型 → 在服务的账户（带 60 秒缓存）
// ---------------------------------------------------------------------------

var (
	servingAccountsMu   sync.Mutex
	servingAccountsAt   time.Time
	servingAccountsData = map[string][]int{}
)

const servingAccountsTTL = 60 * time.Second

func servingAccountsForModels(models []string) map[string][]int {
	servingAccountsMu.Lock()
	defer servingAccountsMu.Unlock()
	if time.Since(servingAccountsAt) < servingAccountsTTL && len(servingAccountsData) > 0 {
		return servingAccountsData
	}
	type row struct {
		Model     string
		AccountId int
	}
	var rows []row
	err := model.DB.Table("abilities AS a").
		Select("DISTINCT a.model AS model, c.account_id AS account_id").
		Joins("JOIN channels c ON c.id = a.channel_id").
		Where("a.enabled = ? AND c.account_id <> 0", true).
		Scan(&rows).Error
	if err != nil {
		// 查不到就沿用旧表：宁可晚 60 秒生效，也不要在一瞬间把所有规则判成「无账户」
		return servingAccountsData
	}
	next := make(map[string][]int, len(rows))
	for _, item := range rows {
		next[item.Model] = append(next[item.Model], item.AccountId)
	}
	servingAccountsData = next
	servingAccountsAt = time.Now()
	return next
}

// ---------------------------------------------------------------------------
// 编码套餐利用率快照（由自动控制任务写入）
// ---------------------------------------------------------------------------

type codingPlanUtilEntry struct {
	Used float64
	At   time.Time
}

var (
	codingPlanUtilMu sync.RWMutex
	codingPlanUtil   = map[int]codingPlanUtilEntry{}
)

// codingPlanUtilizationMaxAge 快照超过这个年龄就不再参与新的判断：既不能拿半小时前
// 的数字把模型锁死，也不能据它放行。已命中的规则不受影响 —— 见
// RefreshModelGuardQuotaState 里「拿不到可信余量就保持上一条决策」。
const codingPlanUtilizationMaxAge = 15 * time.Minute

// RecordCodingPlanUtilization 记下一个账户本轮查到的已用百分比。
func RecordCodingPlanUtilization(accountId int, usedPercent float64) {
	if accountId <= 0 || usedPercent < 0 {
		return
	}
	codingPlanUtilMu.Lock()
	codingPlanUtil[accountId] = codingPlanUtilEntry{Used: usedPercent, At: time.Now()}
	codingPlanUtilMu.Unlock()
}

func codingPlanUtilization(accountId int) (float64, bool) {
	codingPlanUtilMu.RLock()
	entry, ok := codingPlanUtil[accountId]
	codingPlanUtilMu.RUnlock()
	if !ok || time.Since(entry.At) > codingPlanUtilizationMaxAge {
		return 0, false
	}
	return entry.Used, true
}

// ResetModelGuardStateForTest 清空运行时状态（单测用）。
func ResetModelGuardStateForTest() {
	quotaGuardMu.Lock()
	quotaGuardState = map[string]quotaGuardEntry{}
	quotaGuardSeen = map[string]bool{}
	quotaGuardMu.Unlock()
	codingPlanUtilMu.Lock()
	codingPlanUtil = map[int]codingPlanUtilEntry{}
	codingPlanUtilMu.Unlock()
	servingAccountsMu.Lock()
	servingAccountsData = map[string][]int{}
	servingAccountsAt = time.Time{}
	servingAccountsMu.Unlock()
}
