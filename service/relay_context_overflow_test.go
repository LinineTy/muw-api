// @muw-owned
package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/types"
)

func TestDetectUpstreamContextOverflow(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		message string
		limit   int
		ok      bool
	}{
		{"deepseek baseline", 400, "DeepSeek-V4.1-Flash: 292260 > 256000 (includes upstream context baseline) (requested max_tokens 128000", 256000, true},
		{"plain", 400, "DeepSeek-V4.1-Flash: 516785 > 256000", 256000, true},
		{"not overflow", 400, "invalid value: 128000 > 64000 for field max_tokens", 64000, true},
		{"small numbers ignored", 400, "ratio 10 > 8", 0, false},
		{"requested smaller", 500, "1 > 2", 0, false},
		{"wrong status", 502, "292260 > 256000", 0, false},
		{"no pattern", 400, "developer is not one of ['system']", 0, false},
	}
	for _, tc := range cases {
		apiErr := types.NewErrorWithStatusCode(errors.New(tc.message), types.ErrorCodeBadResponseStatusCode, tc.status)
		limit, ok := DetectUpstreamContextOverflow(apiErr)
		if ok != tc.ok || limit != tc.limit {
			t.Fatalf("%s: got (%d, %v), want (%d, %v)", tc.name, limit, ok, tc.limit, tc.ok)
		}
	}
	if _, ok := DetectUpstreamContextOverflow(types.NewErrorWithStatusCode(errors.New("x"), types.ErrorCodeBadResponseStatusCode, http.StatusOK)); ok {
		t.Fatalf("2xx must never be treated as an overflow")
	}
}

func TestShouldWarnContextOverflowIsThrottled(t *testing.T) {
	contextOverflowWarnLock.Lock()
	contextOverflowWarned = map[string]int64{}
	contextOverflowWarnLock.Unlock()
	if !ShouldWarnContextOverflow("m1") {
		t.Fatalf("first call should warn")
	}
	if ShouldWarnContextOverflow("m1") {
		t.Fatalf("second call within the window must be throttled")
	}
	if !ShouldWarnContextOverflow("m2") {
		t.Fatalf("throttle is per model")
	}
}
