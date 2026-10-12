// @muw-owned
package service

import (
	"errors"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// TestIsModelScopeQuotaExhausted 覆盖额度用尽的判定：只认 ModelScope 域名的
// 429 + insufficient balance，并发限流与别的厂商同文案都不算。
func TestIsModelScopeQuotaExhausted(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		err     *types.NewAPIError
		want    bool
	}{
		{
			name:    "额度用尽",
			baseURL: "https://api-inference.modelscope.cn",
			err:     &types.NewAPIError{Err: errors.New("status_code=429, insufficient balance"), StatusCode: 429},
			want:    true,
		},
		{
			name:    "大小写不敏感",
			baseURL: "https://API-Inference.ModelScope.cn/v1",
			err:     &types.NewAPIError{Err: errors.New("Insufficient Balance"), StatusCode: 429},
			want:    true,
		},
		{
			name:    "并发限流不算",
			baseURL: "https://api-inference.modelscope.cn",
			err:     &types.NewAPIError{Err: errors.New("rate limit exceeded"), StatusCode: 429},
			want:    false,
		},
		{
			name:    "别的厂商同文案不受影响",
			baseURL: "https://api.openai.com",
			err:     &types.NewAPIError{Err: errors.New("insufficient balance"), StatusCode: 429},
			want:    false,
		},
		{
			name:    "非 429 不算",
			baseURL: "https://api-inference.modelscope.cn",
			err:     &types.NewAPIError{Err: errors.New("insufficient balance"), StatusCode: 500},
			want:    false,
		},
		{
			name:    "nil error",
			baseURL: "https://api-inference.modelscope.cn",
			err:     nil,
			want:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsModelScopeQuotaExhausted(tc.baseURL, tc.err); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
