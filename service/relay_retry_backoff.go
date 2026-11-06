// @muw-owned
package service

import (
	"context"
	"math/rand"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// 限流类失败的重试等待。上游刚说过"慢一点"，同一秒立刻再打只会继续收到 429，
// 还会把并发请求重新堆到同一条渠道上。
//
// 起始时长逐次翻倍、不超过上限，再加一段随机抖动：抖动是为了让同一时刻涌入的一批
// 请求不要在下一次尝试时再次对齐到同一毫秒。
// 开关与参数见「系统设置 → 请求策略 → 重试」：
// RateLimitRetryBackoffEnabled / BaseMS / MaxMS / JitterPct。
const (
	RelayRateLimitRetryBaseBackoff = 300 * time.Millisecond
	RelayRateLimitRetryMaxBackoff  = 3 * time.Second
)

func relayRateLimitRetryBase() time.Duration {
	if common.RateLimitRetryBackoffBaseMS > 0 {
		return time.Duration(common.RateLimitRetryBackoffBaseMS) * time.Millisecond
	}
	return RelayRateLimitRetryBaseBackoff
}

func relayRateLimitRetryMax(base time.Duration) time.Duration {
	wait := RelayRateLimitRetryMaxBackoff
	if common.RateLimitRetryBackoffMaxMS > 0 {
		wait = time.Duration(common.RateLimitRetryBackoffMaxMS) * time.Millisecond
	}
	if wait < base {
		wait = base
	}
	return wait
}

func relayRateLimitRetryJitterPct() int64 {
	pct := int64(common.RateLimitRetryBackoffJitterPct)
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// IsRateLimitRetryError 判断这次失败是否属于"限流"：上游 429，或本站自己的限流错误码。
func IsRateLimitRetryError(err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	if err.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return err.GetErrorCode() == types.ErrorCodeRateLimitExceeded
}

// RelayRetryBackoff 第 attempt 次重试（attempt 从 1 开始）之前应等待的时长；开关关闭时为 0。
func RelayRetryBackoff(attempt int) time.Duration {
	if !common.RateLimitRetryBackoffEnabled {
		return 0
	}
	if attempt < 1 {
		attempt = 1
	}
	base := relayRateLimitRetryBase()
	maxWait := relayRateLimitRetryMax(base)
	wait := base
	for i := 1; i < attempt && wait < maxWait; i++ {
		wait *= 2
	}
	if wait > maxWait {
		wait = maxWait
	}
	jitter := time.Duration(0)
	if pct := relayRateLimitRetryJitterPct(); pct > 0 {
		if span := int64(wait) * pct / 100; span > 0 {
			jitter = time.Duration(rand.Int63n(span))
		}
	}
	return wait + jitter
}

// SleepBeforeRateLimitRetryWithWait 与 SleepBeforeRateLimitRetry 同义，另外把**实际**等待时长
// 交给调用方 —— 决策链路据此写明"这次重试等了多久"。
func SleepBeforeRateLimitRetryWithWait(ctx context.Context, attempt int) (time.Duration, bool) {
	wait := RelayRetryBackoff(attempt)
	if wait <= 0 {
		return 0, true
	}
	if ctx == nil {
		time.Sleep(wait)
		return wait, true
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0, false
	case <-timer.C:
		return wait, true
	}
}

// SleepBeforeRateLimitRetry 按 RelayRetryBackoff 等待，客户端断开或请求取消时提前返回 false。
func SleepBeforeRateLimitRetry(ctx context.Context, attempt int) bool {
	_, ok := SleepBeforeRateLimitRetryWithWait(ctx, attempt)
	return ok
}
