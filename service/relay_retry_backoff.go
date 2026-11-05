// @muw-owned
package service

import (
	"context"
	"math/rand"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// 限流类失败的重试等待。上游刚说过"慢一点"，同一秒立刻再打只会继续收到 429，
// 还会把并发请求重新堆到同一条渠道上。
//
// 退避口径与风控批量分析的重试一致（指数退避），额外加 0~50% 的随机抖动：抖动是为了
// 让同一时刻涌入的一批请求不要在下一次尝试时再次对齐到同一毫秒。
const (
	RelayRateLimitRetryBaseBackoff = 300 * time.Millisecond
	RelayRateLimitRetryMaxBackoff  = 3 * time.Second
)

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

// RelayRetryBackoff 第 attempt 次重试（attempt 从 1 开始）之前应等待的时长。
func RelayRetryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	wait := RelayRateLimitRetryBaseBackoff
	for i := 1; i < attempt && wait < RelayRateLimitRetryMaxBackoff; i++ {
		wait *= 2
	}
	if wait > RelayRateLimitRetryMaxBackoff {
		wait = RelayRateLimitRetryMaxBackoff
	}
	jitter := time.Duration(0)
	if half := int64(wait / 2); half > 0 {
		jitter = time.Duration(rand.Int63n(half))
	}
	return wait + jitter
}

// SleepBeforeRateLimitRetry 按 RelayRetryBackoff 等待，客户端断开或请求取消时提前返回 false。
func SleepBeforeRateLimitRetry(ctx context.Context, attempt int) bool {
	wait := RelayRetryBackoff(attempt)
	if wait <= 0 {
		return true
	}
	if ctx == nil {
		time.Sleep(wait)
		return true
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
