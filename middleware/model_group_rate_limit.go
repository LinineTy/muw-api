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

	"github.com/gin-gonic/gin"
)

// 限速（）：一次请求命中的每条限速各自判定，任一超限回 429（谁写响应见下）。
// 计数口径：渠道 × 模型 = 全站共享一个桶（保护上游）；用户侧各档按用户各自计数。
// 窗口：QPS = 1 秒固定窗、RPM = 60 秒固定窗、"窗口档"按记录里配的秒数；
// 窗口档里的"成功上限"只有成功请求才计数（在飞占位、收尾释放）。

var memoryLimiterOnce sync.Once

// "成功计数"的两个 Lua：判定时占一格，收尾时释放并按结果决定是否计入成功数。
const redisSuccessReserveScript = `
local limit = tonumber(ARGV[1])
local ttl = tonumber(ARGV[2])
local done = tonumber(redis.call('GET', KEYS[1]) or '0')
local inflight = tonumber(redis.call('GET', KEYS[2]) or '0')
if done + inflight >= limit then
  return 0
end
redis.call('INCR', KEYS[2])
redis.call('EXPIRE', KEYS[2], ttl)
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
// 自身的 TTL 兜底，最坏卡一个窗口）。
func CheckGatewayRateLimit(c *gin.Context, channelId int, modelName string) *types.NewAPIError {
	for _, rule := range model.GatewayRateLimitRules(c.GetInt("id"), channelId, modelName, currentUsingGroup(c)) {
		if !rule.HasAny() {
			continue
		}
		reservation, limitErr := applyRateRule(c, rule, true)
		if limitErr != nil {
			return limitErr
		}
		appendGatewayRateLimitReservation(c, reservation)
	}
	return nil
}

// gatewayRateLimitReservationsKey 存本次请求在 gateway 桶里占下的成功计数位。
const gatewayRateLimitReservationsKey = "mg_gateway_rate_limit_reservations"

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

// rateLimitError 造一条 429：不重试（同一档对所有渠道一致）。
func rateLimitError(message string) *types.NewAPIError {
	return types.NewError(
		errors.New(message),
		types.ErrorCodeRateLimitExceeded,
		types.ErrOptionWithStatusCode(http.StatusTooManyRequests),
		types.ErrOptionWithSkipRetry(),
	)
}

// applyRateRule 判定一条限速档；点被占掉时返回占位（收尾要释放），第二返回值非 nil 表示超限
// —— 只造错误、不写响应，写响应交给调用方。
func applyRateRule(c *gin.Context, rule model.RateLimitRule, withSuccess bool) (*ruleReservation, *types.NewAPIError) {
	if rule.Qps > 0 && !takeFixedWindow(c, rule.Key+":qps", rule.Qps, 1) {
		return nil, rateLimitError(fmt.Sprintf("已达每秒请求上限（%d 次/秒）：%s", rule.Qps, rule.Target))
	}
	if rule.Rpm > 0 && !takeFixedWindow(c, rule.Key+":rpm", rule.Rpm, 60) {
		return nil, rateLimitError(fmt.Sprintf("已达每分钟请求上限（%d 次/分钟）：%s", rule.Rpm, rule.Target))
	}
	if rule.WindowSeconds <= 0 {
		return nil, nil
	}
	if rule.WindowTotal > 0 && !takeFixedWindow(c, rule.Key+":win", rule.WindowTotal, rule.WindowSeconds) {
		return nil, rateLimitError(fmt.Sprintf("已达每 %d 秒请求上限（%d 次）：%s", rule.WindowSeconds, rule.WindowTotal, rule.Target))
	}
	if withSuccess && rule.WindowSuccess > 0 {
		reservation, allowed := reserveSuccessWindow(rule)
		if !allowed {
			return nil, rateLimitError(fmt.Sprintf("已达每 %d 秒成功请求上限（%d 次）：%s", rule.WindowSeconds, rule.WindowSuccess, rule.Target))
		}
		return reservation, nil
	}
	return nil, nil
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

// ruleReservation 成功计数档的占位：占一格等结果，收尾时释放；成功的才计入成功数。
type ruleReservation struct {
	memory      *common.RateLimitReservation
	successKey  string
	inflightKey string
	ttl         int64
}

func (r *ruleReservation) Complete(success bool) {
	if r == nil {
		return
	}
	if r.memory != nil {
		r.memory.Complete(success)
		return
	}
	flag := "0"
	if success {
		flag = "1"
	}
	if _, err := common.RDB.Eval(context.Background(), redisSuccessCompleteScript,
		[]string{r.successKey, r.inflightKey}, r.ttl, flag).Result(); err != nil {
		common.SysLog("成功计数收尾失败: " + err.Error())
	}
}

func reserveSuccessWindow(rule model.RateLimitRule) (*ruleReservation, bool) {
	window := rule.WindowSeconds
	if window <= 0 {
		window = 60
	}
	if common.RedisEnabled && common.RDB != nil {
		bucket := time.Now().Unix() / window
		successKey := fmt.Sprintf("%s:mg:%s:s:%d", redisRateLimitNamespace, rule.Key, bucket)
		inflightKey := fmt.Sprintf("%s:mg:%s:i", redisRateLimitNamespace, rule.Key)
		ttl := window * 2
		if ttl < 60 {
			ttl = 60
		}
		allowed, err := common.RDB.Eval(context.Background(), redisSuccessReserveScript,
			[]string{successKey, inflightKey}, rule.WindowSuccess, ttl).Int64()
		if err == nil {
			if allowed == 0 {
				return nil, false
			}
			return &ruleReservation{successKey: successKey, inflightKey: inflightKey, ttl: ttl}, true
		}
		common.SysLog("成功计数占位失败，退回内存计数: " + err.Error())
	}
	reservation := inMemoryRateLimiter.Reserve("MGRLS:"+rule.Key, rule.WindowSuccess, window)
	if reservation == nil {
		return nil, false
	}
	return &ruleReservation{memory: reservation}, true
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
