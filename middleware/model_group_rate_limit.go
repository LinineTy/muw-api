// @muw-owned
package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// 限速（）：一次请求命中的每条限速各自判定，任一超限回 429（谁写响应见下）。
// 计数口径：渠道 × 模型 = 全站共享一个桶（保护上游）；用户侧各档按用户各自计数。
// 超限后的处置按桶区分：桶按渠道分开算的（channel / channel_model / channel_model_group /
// user_channel / user_channel_model）只说明这一条渠道满了 ⇒ 换渠道重试；其余档对所有
// 渠道一致 ⇒ 当轮终止（错误带 SkipRetry）。
// 窗口：QPS = 1 秒固定窗、RPM = 60 秒固定窗、"窗口档"按记录里配的秒数；
// 窗口档里的"成功上限"只有成功请求才计数（在飞占位、收尾释放）。
// "并发上限"（Concurrency）限的是**同时在飞**的请求数：超限直接 429、不排队；它与成功上限
// 共用同一个在飞位 —— 一次请求只占一格。没挂本中间件收尾的路由靠占位 TTL 兜底。

var memoryLimiterOnce sync.Once

// "在飞占位 / 成功计数"的两个 Lua：判定时占一格，收尾时释放并按结果决定是否计入成功数。
// ARGV: 1=成功上限（0=不设）、2=并发上限（0=不设）、3=成功键 ttl、4=在飞键 ttl；
// 返回 0=成功上限满、2=并发满、1=占到位。
const redisSuccessReserveScript = `
local limit = tonumber(ARGV[1])
local cap = tonumber(ARGV[2])
local success_ttl = tonumber(ARGV[3])
local inflight_ttl = tonumber(ARGV[4])
local inflight = tonumber(redis.call('GET', KEYS[2]) or '0')
if cap > 0 and inflight >= cap then
  return 2
end
if limit > 0 then
  local done = tonumber(redis.call('GET', KEYS[1]) or '0')
  if done + inflight >= limit then
    return 0
  end
end
redis.call('INCR', KEYS[2])
redis.call('EXPIRE', KEYS[2], inflight_ttl)
return 1
`

const redisSuccessCompleteScript = `
local ttl = tonumber(ARGV[1])
local inflight = tonumber(redis.call('GET', KEYS[2]) or '0')
if inflight > 0 then
  redis.call('DECR', KEYS[2])
end
if ARGV[2] == '1' then
  redis.call('INCR', KEYS[1])
  redis.call('EXPIRE', KEYS[1], ttl)
end
return 1
`

// ModelGroupRateLimit 用户侧限速（挂在 relay 与任务/视频等转发路由上）。
func ModelGroupRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 进程内限流器（无 Redis 时的计数兜底）只初始化一次。过期时长用全局那份：
		// Init 幂等且先到先得，这里塞个更短的值会把其它限速的空闲淘汰一并改短。
		memoryLimiterOnce.Do(func() { inMemoryRateLimiter.Init(common.RateLimitKeyExpirationDuration) })

		var pending []*ruleReservation
		defer func() {
			gatewayPending := takeGatewayRateLimitReservations(c)
			if len(pending) == 0 && len(gatewayPending) == 0 {
				return
			}
			succeeded := modelRequestSucceeded(c)
			for _, reservation := range pending {
				reservation.Complete(succeeded)
			}
			for _, reservation := range gatewayPending {
				reservation.Complete(succeeded)
			}
		}()

		userId := c.GetInt("id")
		if userId > 0 {
			for _, rule := range model.UserRateLimitRules(userId, currentUsingGroup(c)) {
				if !rule.HasAny() {
					continue
				}
				reservation, limitErr := applyRateRule(c, rule, true)
				if limitErr != nil {
					// 用户侧限速发生在选路之前，健康度记不到这一步；补一条使用日志。
					service.RecordSystemRejectLog(c, nil, limitErr, "", 0)
					abortWithOpenAiMessage(c, http.StatusTooManyRequests, limitErr.Error())
					return
				}
				if reservation != nil {
					pending = append(pending, reservation)
				}
			}
		}
		c.Next()
	}
}

// CheckGatewayRateLimit 选完渠道、发上游之前判的桶：模型 / 渠道 / 渠道 × 模型 / 渠道 × 模型组
// （全站共享，保护上游）与 用户 × 模型 / 用户 × 渠道 / 用户 × 渠道 × 模型（按用户各自算）。
// 超限返回一个 429 错误、**不写响应** —— 由调用方按普通错误处理：
// 写响应的地方只该有一处，否则调用方以为拿到了渠道、会继续把请求打到上游。
// nil = 放行。成功计数同样生效：占位挂到请求上下文，由 ModelGroupRateLimit 收尾时按
// 实际结果释放（没挂那个中间件的路由 —— playground / 图片 / 任务 / 视频等 —— 靠占位
// 自身的 TTL 兜底：成功档按窗口失效，并发档最长 inflightIdleTTL）。
func CheckGatewayRateLimit(c *gin.Context, channelId int, modelName string) *types.NewAPIError {
	var taken []*ruleReservation
	for _, rule := range model.GatewayRateLimitRules(c.GetInt("id"), channelId, modelName, currentUsingGroup(c)) {
		if !rule.HasAny() {
			continue
		}
		reservation, limitErr := applyRateRule(c, rule, true)
		if limitErr != nil {
			// 这一档被拒 ⇒ 这一轮不会真的打到上游：本轮前面几档已经占下的位子当场按失败
			// 收尾。留在上下文里等下一次收尾的话，换一条渠道成功后它们会被记成成功数。
			completeReservations(taken, false)
			return limitErr
		}
		if reservation != nil {
			taken = append(taken, reservation)
		}
	}
	for _, reservation := range taken {
		appendGatewayRateLimitReservation(c, reservation)
	}
	return nil
}

// CheckAccountRateLimit 账户级限速：在选定账户之后、发上游之前判（账户桶是该账户
// 所有渠道合计，与渠道桶分开算）。命中返回 429、不写响应 —— 由调用方换账户或换渠道。
func CheckAccountRateLimit(c *gin.Context, accountId int, modelName string) *types.NewAPIError {
	if accountId <= 0 {
		return nil
	}
	var taken []*ruleReservation
	for _, rule := range model.AccountRateLimitRules(accountId, modelName) {
		if !rule.HasAny() {
			continue
		}
		reservation, limitErr := applyRateRule(c, rule, true)
		if limitErr != nil {
			// 这个账户这一轮被拒、要换下一个账户：已经占下的位子先还回去，
			// 否则下一个账户打成功时会把它们记成成功数。
			completeReservations(taken, false)
			return limitErr
		}
		if reservation != nil {
			taken = append(taken, reservation)
		}
	}
	// 占位挂到请求上下文，收尾由 ModelGroupRateLimit 的 defer 统一释放。
	for _, reservation := range taken {
		appendGatewayRateLimitReservation(c, reservation)
	}
	return nil
}

// gatewayRateLimitReservationsKey 存本次请求在 gateway 桶里占下的成功计数位。
const gatewayRateLimitReservationsKey = "mg_gateway_rate_limit_reservations"

// completeReservations 按给定结果收尾一批占位（判定中途被拒时用）。
func completeReservations(reservations []*ruleReservation, success bool) {
	for _, reservation := range reservations {
		reservation.Complete(success)
	}
}

func appendGatewayRateLimitReservation(c *gin.Context, reservation *ruleReservation) {
	if c == nil || reservation == nil {
		return
	}
	existing, _ := c.Get(gatewayRateLimitReservationsKey)
	pending, _ := existing.([]*ruleReservation)
	c.Set(gatewayRateLimitReservationsKey, append(pending, reservation))
}

func takeGatewayRateLimitReservations(c *gin.Context) []*ruleReservation {
	if c == nil {
		return nil
	}
	existing, _ := c.Get(gatewayRateLimitReservationsKey)
	pending, _ := existing.([]*ruleReservation)
	return pending
}

// ReleaseGatewayRateLimitReservations 立刻收尾本次尝试占下的在飞位/成功位，
// 并清空上下文里的待收尾列表。重试换渠道或换账户前调用一次：上一轮失败的尝试
// 当场把位子还回去，不会占到整个请求结束 —— 否则一个重试三次的请求会在同一个桶里
// 同时占三格，小并发上限（如账户级 10）会被自己撑满。
// 没挂 ModelGroupRateLimit 的路由没有 defer 兜底，这类调用点就是唯一收尾点；
// 已收尾过的列表在中间件的 defer 里看到的是空列表，不会重复 Complete。
func ReleaseGatewayRateLimitReservations(c *gin.Context, success bool) {
	if c == nil {
		return
	}
	pending := takeGatewayRateLimitReservations(c)
	if len(pending) == 0 {
		return
	}
	c.Set(gatewayRateLimitReservationsKey, []*ruleReservation(nil))
	for _, reservation := range pending {
		reservation.Complete(success)
	}
}

// rateLimitError 造一条 429。retryOnOtherChannel 只对"桶按渠道分开算"的档为真：
// 换一条渠道就是另一个桶，调用方可以继续选路；其余档对所有渠道一致，重试没有意义。
func rateLimitError(message string, retryOnOtherChannel bool) *types.NewAPIError {
	opts := []types.NewAPIErrorOptions{types.ErrOptionWithStatusCode(http.StatusTooManyRequests)}
	if !retryOnOtherChannel {
		opts = append(opts, types.ErrOptionWithSkipRetry())
	}
	return types.NewError(errors.New(message), types.ErrorCodeRateLimitExceeded, opts...)
}

// applyRateRule 判定一条限速档；点被占掉时返回占位（收尾要释放），第二返回值非 nil 表示超限
// —— 只造错误、不写响应，写响应交给调用方。
func applyRateRule(c *gin.Context, rule model.RateLimitRule, withSuccess bool) (*ruleReservation, *types.NewAPIError) {
	if rule.Qps > 0 && !takeFixedWindow(c, rule.Key+":qps", rule.Qps, 1) {
		return nil, rateLimitError(fmt.Sprintf("已达每秒请求上限（%d 次/秒）：%s", rule.Qps, rule.Target), rule.ChannelScoped)
	}
	if rule.Rpm > 0 && !takeFixedWindow(c, rule.Key+":rpm", rule.Rpm, 60) {
		return nil, rateLimitError(fmt.Sprintf("已达每分钟请求上限（%d 次/分钟）：%s", rule.Rpm, rule.Target), rule.ChannelScoped)
	}
	if rule.WindowSeconds > 0 && rule.WindowTotal > 0 &&
		!takeFixedWindow(c, rule.Key+":win", rule.WindowTotal, rule.WindowSeconds) {
		return nil, rateLimitError(fmt.Sprintf("已达每 %d 秒请求上限（%d 次）：%s", rule.WindowSeconds, rule.WindowTotal, rule.Target), rule.ChannelScoped)
	}
	// 在飞档：并发上限对所有请求生效；成功上限只有成功请求才计数（两者共用同一个在飞位）。
	countSuccess := withSuccess && rule.WindowSuccess > 0
	if rule.Concurrency <= 0 && !countSuccess {
		return nil, nil
	}
	reservation, outcome := reserveInflight(rule, countSuccess)
	switch outcome {
	case inflightSuccessFull:
		return nil, rateLimitError(fmt.Sprintf("已达每 %d 秒成功请求上限（%d 次）：%s", rule.WindowSeconds, rule.WindowSuccess, rule.Target), rule.ChannelScoped)
	case inflightConcurrencyFull:
		return nil, rateLimitError(fmt.Sprintf("已达并发上限（%d 个同时在飞）：%s", rule.Concurrency, rule.Target), rule.ChannelScoped)
	}
	return reservation, nil
}

// takeFixedWindow 固定窗计数：有 Redis 走 Lua（全站一致），否则退回进程内计数。
func takeFixedWindow(c *gin.Context, key string, limit int, windowSeconds int64) bool {
	if common.RedisEnabled && common.RDB != nil {
		allowed, _, _, err := redisFixedWindowTake(c.Request.Context(), redisRateLimitNamespace+":mg:"+key, limit, windowSeconds)
		if err == nil {
			return allowed
		}
		common.SysLog("固定窗限流不可用，退回内存计数: " + err.Error())
	}
	return inMemoryRateLimiter.Request("MGRL:"+key, limit, windowSeconds)
}

// ruleReservation 在飞档的占位：占一格等结果，收尾时释放；配了成功上限且成功时才计入成功数。
type ruleReservation struct {
	memory      *common.RateLimitReservation
	successKey  string
	inflightKey string
	ttl         int64
	// countSuccess 这条档是否要按结果计入成功数（只配并发上限时为 false）。
	countSuccess bool
	// memoryInflightKey 无 Redis 时的进程内在飞键（与 Redis 的 inflightKey 互斥）。
	memoryInflightKey string
}

func (r *ruleReservation) Complete(success bool) {
	if r == nil {
		return
	}
	if r.memoryInflightKey != "" {
		releaseInflight(r.memoryInflightKey)
	}
	if r.memory != nil {
		r.memory.Complete(success)
		return
	}
	if r.inflightKey == "" {
		return
	}
	flag := "0"
	if success && r.countSuccess {
		flag = "1"
	}
	if _, err := common.RDB.Eval(context.Background(), redisSuccessCompleteScript,
		[]string{r.successKey, r.inflightKey}, r.ttl, flag).Result(); err != nil {
		common.SysLog("在飞占位收尾失败: " + err.Error())
	}
}

// inflightOutcome 占在飞位的结果。
type inflightOutcome int

const (
	inflightAllowed inflightOutcome = iota
	inflightSuccessFull
	inflightConcurrencyFull
)

// reserveInflight 占一个在飞位（并发上限与成功上限共用同一个键，一次请求只占一格）。
// 有 Redis 走 Lua（全站一致）；否则退回进程内计数 —— 与固定窗的内存兜底同一限制：
// 多实例各算各的。
func reserveInflight(rule model.RateLimitRule, countSuccess bool) (*ruleReservation, inflightOutcome) {
	window := rule.WindowSeconds
	if window <= 0 {
		window = 60
	}
	// 成功档的键按窗口失效；在飞位的存活时间单独算，见下面的 inflightTTL。
	successTTL := window * 2
	if successTTL < 60 {
		successTTL = 60
	}
	// 在飞位的 TTL：配了成功上限时与成功档同一个窗口 —— 漏收尾的位若活得比窗口久，
	// 会一直算进 done+inflight，把整个成功档卡住；只有并发上限时拉到 inflightIdleTTL，
	// 跑了一小时的长流式请求不会被当成已结束（与无 Redis 的进程内计数同口径）。
	inflightTTL := successTTL
	if !countSuccess && inflightTTL < int64(inflightIdleTTL/time.Second) {
		inflightTTL = int64(inflightIdleTTL / time.Second)
	}
	successLimit := 0
	if countSuccess {
		successLimit = rule.WindowSuccess
	}
	if common.RedisEnabled && common.RDB != nil {
		bucket := time.Now().Unix() / window
		successKey := fmt.Sprintf("%s:mg:%s:s:%d", redisRateLimitNamespace, rule.Key, bucket)
		inflightKey := fmt.Sprintf("%s:mg:%s:i", redisRateLimitNamespace, rule.Key)
		code, err := common.RDB.Eval(context.Background(), redisSuccessReserveScript,
			[]string{successKey, inflightKey}, successLimit, rule.Concurrency, successTTL, inflightTTL).Int64()
		if err == nil {
			switch code {
			case 0:
				return nil, inflightSuccessFull
			case 2:
				return nil, inflightConcurrencyFull
			}
			return &ruleReservation{
				successKey:   successKey,
				inflightKey:  inflightKey,
				ttl:          successTTL,
				countSuccess: countSuccess,
			}, inflightAllowed
		}
		common.SysLog("在飞占位失败，退回内存计数: " + err.Error())
	}
	memKey := "MGRLI:" + rule.Key
	if !acquireInflight(memKey, rule.Concurrency) {
		return nil, inflightConcurrencyFull
	}
	if countSuccess {
		reservation := inMemoryRateLimiter.Reserve("MGRLS:"+rule.Key, rule.WindowSuccess, window)
		if reservation == nil {
			releaseInflight(memKey)
			return nil, inflightSuccessFull
		}
		return &ruleReservation{memory: reservation, countSuccess: true, memoryInflightKey: memKey}, inflightAllowed
	}
	return &ruleReservation{memoryInflightKey: memKey}, inflightAllowed
}

// 无 Redis 时的在飞计数：进程内按 key 记录每个占位的时间戳，收尾释放。
// **每个位最多活 inflightIdleTTL**：漏了收尾（异常路径 / 没挂收尾中间件的路由）或前端断开
// 留下的残位到期自动作废，不会永久占住一条渠道 —— 之前只看"整个键最后一次被碰的时间"，
// 满命中也会刷新它，于是只要有人持续来撞，残位就永远续命，渠道一直报"已达并发上限"。
// 取值在"残位多久能自愈"与"真实长请求不被误判过期"之间折中：relay 主路径现在按每次
// 尝试收尾，残位基本只剩不挂收尾中间件的路由，1 小时足够兜底，也不会把跑了半小时的
// 长流式请求算成已结束。
const inflightIdleTTL = time.Hour

type inflightEntry struct {
	// slots 是当前占着位的请求的占位时间（升序）。cap 由调用时传入，不存这里。
	slots []time.Time
}

var (
	inflightLock    sync.Mutex
	inflightEntries = map[string]*inflightEntry{}
)

// prune 丢掉超过 inflightIdleTTL 的占位（位子到期作废）。
func (e *inflightEntry) prune(now time.Time) {
	live := e.slots[:0]
	for _, at := range e.slots {
		if now.Sub(at) <= inflightIdleTTL {
			live = append(live, at)
		}
	}
	e.slots = live
}

// acquireInflight 占一格；cap <= 0 表示这档没配并发上限（只借道去占成功位），不设限。
func acquireInflight(key string, cap int) bool {
	inflightLock.Lock()
	defer inflightLock.Unlock()
	now := time.Now()
	for k, entry := range inflightEntries {
		entry.prune(now)
		if len(entry.slots) == 0 {
			delete(inflightEntries, k)
		}
	}
	entry := inflightEntries[key]
	if entry == nil {
		entry = &inflightEntry{}
		inflightEntries[key] = entry
	}
	if cap > 0 && len(entry.slots) >= cap {
		return false
	}
	entry.slots = append(entry.slots, now)
	return true
}

// releaseInflight 释放一格。按时间顺序取最早的那个：正常收尾就是自己的位；漏收尾的位
// 也会被后来的释放挤出队列，不会堆积成永久占用。
func releaseInflight(key string) {
	inflightLock.Lock()
	defer inflightLock.Unlock()
	entry := inflightEntries[key]
	if entry == nil || len(entry.slots) == 0 {
		return
	}
	entry.slots = entry.slots[1:]
	if len(entry.slots) == 0 {
		delete(inflightEntries, key)
	}
}

func currentUsingGroup(c *gin.Context) string {
	if v := common.GetContextKeyString(c, constant.ContextKeyUsingGroup); v != "" {
		return v
	}
	if v := common.GetContextKeyString(c, constant.ContextKeyTokenGroup); v != "" {
		return v
	}
	return common.GetContextKeyString(c, constant.ContextKeyUserGroup)
}

// modelRequestSucceeded 请求是否算成功（用于"只有成功才计数"的那一档）。
func modelRequestSucceeded(c *gin.Context) bool {
	if c.Writer.Status() >= 400 {
		return false
	}
	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
	return status == nil || !status.ResponseFailed()
}
