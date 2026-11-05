// @muw-owned
package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func TestRelayRetryBackoffGrowsAndCaps(t *testing.T) {
	cases := []struct {
		attempt int
		min     time.Duration
		max     time.Duration
	}{
		{1, RelayRateLimitRetryBaseBackoff, RelayRateLimitRetryBaseBackoff * 3 / 2},
		{2, 2 * RelayRateLimitRetryBaseBackoff, 3 * RelayRateLimitRetryBaseBackoff},
		{3, 4 * RelayRateLimitRetryBaseBackoff, 6 * RelayRateLimitRetryBaseBackoff},
		{20, RelayRateLimitRetryMaxBackoff, RelayRateLimitRetryMaxBackoff * 3 / 2},
		{0, RelayRateLimitRetryBaseBackoff, RelayRateLimitRetryBaseBackoff * 3 / 2},
	}
	for _, tc := range cases {
		for i := 0; i < 50; i++ {
			got := RelayRetryBackoff(tc.attempt)
			if got < tc.min || got >= tc.max {
				t.Fatalf("attempt %d: backoff %s outside [%s, %s)", tc.attempt, got, tc.min, tc.max)
			}
		}
	}
}

func TestIsRateLimitRetryError(t *testing.T) {
	tooMany := types.NewErrorWithStatusCode(errors.New("429"), types.ErrorCodeBadResponseStatusCode, http.StatusTooManyRequests)
	if !IsRateLimitRetryError(tooMany) {
		t.Fatalf("429 should be treated as a rate-limit retry")
	}
	if IsRateLimitRetryError(types.NewErrorWithStatusCode(errors.New("502"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)) {
		t.Fatalf("502 must not be treated as a rate-limit retry")
	}
	if IsRateLimitRetryError(nil) {
		t.Fatalf("nil error is not a rate-limit retry")
	}
	if !IsRateLimitRetryError(types.NewError(errors.New("limit"), types.ErrorCodeRateLimitExceeded)) {
		t.Fatalf("gateway rate-limit error code should be a rate-limit retry")
	}
}

func TestSleepBeforeRateLimitRetryHonoursCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if SleepBeforeRateLimitRetry(ctx, 5) {
		t.Fatalf("cancelled context should abort the wait")
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("cancelled wait took %s, expected an immediate return", elapsed)
	}
}

// 开关与参数生效：关闭不等待，自定义基准/上限/抖动按设置取值。
func TestRelayRetryBackoffHonoursSettings(t *testing.T) {
	prevEnabled := common.RateLimitRetryBackoffEnabled
	prevBase := common.RateLimitRetryBackoffBaseMS
	prevMax := common.RateLimitRetryBackoffMaxMS
	prevJitter := common.RateLimitRetryBackoffJitterPct
	t.Cleanup(func() {
		common.RateLimitRetryBackoffEnabled = prevEnabled
		common.RateLimitRetryBackoffBaseMS = prevBase
		common.RateLimitRetryBackoffMaxMS = prevMax
		common.RateLimitRetryBackoffJitterPct = prevJitter
	})

	common.RateLimitRetryBackoffEnabled = false
	if got := RelayRetryBackoff(1); got != 0 {
		t.Fatalf("disabled backoff must be zero, got %s", got)
	}

	common.RateLimitRetryBackoffEnabled = true
	common.RateLimitRetryBackoffBaseMS = 200
	common.RateLimitRetryBackoffMaxMS = 500
	common.RateLimitRetryBackoffJitterPct = 0
	expected := map[int]time.Duration{
		1: 200 * time.Millisecond,
		2: 400 * time.Millisecond,
		3: 500 * time.Millisecond,
		9: 500 * time.Millisecond,
	}
	for attempt, want := range expected {
		if got := RelayRetryBackoff(attempt); got != want {
			t.Fatalf("attempt %d with custom settings: got %s, want %s", attempt, got, want)
		}
	}

	common.RateLimitRetryBackoffJitterPct = 50
	for i := 0; i < 50; i++ {
		got := RelayRetryBackoff(1)
		if got < 200*time.Millisecond || got >= 300*time.Millisecond {
			t.Fatalf("jittered backoff %s outside [200ms, 300ms)", got)
		}
	}
}
