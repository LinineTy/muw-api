package service

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 手动停用规则的连续命中计数。
//
// 命中一次就停账户对部分状态码偏重：同一状态码既可能意味着该账户不可用，也可能只是
// 这一条请求的形态不被上游接受。因此按账户配阈值：连续命中 N 次且期间无成功
// 才停用，任一次成功都清零（连续 ≠ 累计）。状态只在内存，重启即清零。
const accountRuleHitWindow = 10 * time.Minute

type accountRuleHitState struct {
	hits   int
	lastAt time.Time
}

var (
	accountRuleHitMu     sync.Mutex
	accountRuleHitStates = make(map[int]*accountRuleHitState)
)

// NoteAccountRuleHit 记一次规则命中，返回(当前连续命中次数, 是否达到阈值)。
// threshold <= 1 直接判为达到，保持「首次命中即停」的存量行为。
func NoteAccountRuleHit(accountId int, threshold int, now time.Time) (int, bool) {
	if accountId <= 0 {
		return 0, false
	}
	if threshold <= 1 {
		return 1, true
	}
	accountRuleHitMu.Lock()
	defer accountRuleHitMu.Unlock()
	state := accountRuleHitStates[accountId]
	// 超出窗口的命中不算「连续」：两条不该被关联的偶发错误攒不到一起。
	if state != nil && now.Sub(state.lastAt) > accountRuleHitWindow {
		state = nil
	}
	if state == nil {
		state = &accountRuleHitState{}
		accountRuleHitStates[accountId] = state
	}
	state.hits++
	state.lastAt = now
	hits := state.hits
	if len(accountRuleHitStates) > 512 {
		sweepAccountRuleHitsLocked(now)
	}
	return hits, hits >= threshold
}

// accountRuleHitOnceKey 存本次请求里已记过命中的账户（gin context）。
const accountRuleHitOnceKey = "muw_account_rule_hit_counted"

// NoteAccountRuleHitForRequest 同 NoteAccountRuleHit，但同一请求内同一账户只记一次：
// 重试会把同一账户连打多次，按尝试计数会让一条请求吃满阈值。
// 返回 (hits, reached, counted)：counted=false 表示本次请求里这个账户已经记过，
// 调用方应直接跳过（既不重复累加，也不重复停用/写日志）。
func NoteAccountRuleHitForRequest(c *gin.Context, accountId int, threshold int, now time.Time) (int, bool, bool) {
	if c != nil {
		counted, _ := c.Get(accountRuleHitOnceKey)
		set, ok := counted.(map[int]struct{})
		if !ok {
			set = make(map[int]struct{}, 2)
			c.Set(accountRuleHitOnceKey, set)
		}
		if _, done := set[accountId]; done {
			return peekAccountRuleHits(accountId, now), false, false
		}
		set[accountId] = struct{}{}
	}
	hits, reached := NoteAccountRuleHit(accountId, threshold, now)
	return hits, reached, true
}

// peekAccountRuleHits 只读当前连续命中次数（窗口外视为 0）。
func peekAccountRuleHits(accountId int, now time.Time) int {
	accountRuleHitMu.Lock()
	defer accountRuleHitMu.Unlock()
	if state := accountRuleHitStates[accountId]; state != nil && now.Sub(state.lastAt) <= accountRuleHitWindow {
		return state.hits
	}
	return 0
}

// ResetAccountRuleHits 该账户成功一次即清零连续计数。
func ResetAccountRuleHits(accountId int) {
	if accountId <= 0 {
		return
	}
	accountRuleHitMu.Lock()
	delete(accountRuleHitStates, accountId)
	accountRuleHitMu.Unlock()
}

// sweepAccountRuleHitsLocked 清掉窗口外的残留条目，防长期运行的 map 无界增长。
// 调用方必须持有 accountRuleHitMu。
func sweepAccountRuleHitsLocked(now time.Time) {
	for accountId, state := range accountRuleHitStates {
		if now.Sub(state.lastAt) > accountRuleHitWindow {
			delete(accountRuleHitStates, accountId)
		}
	}
}
