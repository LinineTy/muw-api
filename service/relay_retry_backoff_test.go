// @muw-owned
package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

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
