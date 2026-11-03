// @muw-owned
package service

import (
	"errors"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// TestShouldDisableByRule 覆盖手动停用规则：状态码必填；错误信息可选，填了才要求同时命中。
func TestShouldDisableByRule(t *testing.T) {
	cases := []struct {
		name        string
		statusCodes string
		keywords    string
		err         *types.NewAPIError
		want        bool
	}{
		{
			name:        "两项都命中",
			statusCodes: "429",
			keywords:    "insufficient balance",
			err:         &types.NewAPIError{Err: errors.New("status_code=429, insufficient balance"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "只中状态码不停用",
			statusCodes: "429",
			keywords:    "insufficient balance",
			err:         &types.NewAPIError{Err: errors.New("status_code=429, rate limited"), StatusCode: 429},
			want:        false,
		},
		{
			name:        "只中关键词不停用",
			statusCodes: "429",
			keywords:    "insufficient balance",
			err:         &types.NewAPIError{Err: errors.New("status_code=500, insufficient balance"), StatusCode: 500},
			want:        false,
		},
		{
			name:        "范围写法",
			statusCodes: "400-499,502",
			keywords:    "used up",
			err:         &types.NewAPIError{Err: errors.New("quota used up"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "大小写不敏感",
			statusCodes: "429",
			keywords:    "INSUFFICIENT BALANCE",
			err:         &types.NewAPIError{Err: errors.New("Insufficient Balance"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "关键词多行命中任一",
			statusCodes: "429",
			keywords:    "quota\ninsufficient balance",
			err:         &types.NewAPIError{Err: errors.New("insufficient balance"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "Ollama 免费额度",
			statusCodes: "429",
			keywords:    "You reached the Free usage limit",
			err:         &types.NewAPIError{Err: errors.New("status_code=429, You reached the Free usage limit. Pro is $20/month"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "只配状态码即停用",
			statusCodes: "429",
			keywords:    "",
			err:         &types.NewAPIError{Err: errors.New("insufficient balance"), StatusCode: 429},
			want:        true,
		},
		{
			name:        "只配状态码、状态码不匹配",
			statusCodes: "429",
			keywords:    "",
			err:         &types.NewAPIError{Err: errors.New("server error"), StatusCode: 500},
			want:        false,
		},
		{
			name:        "只配关键词不生效",
			statusCodes: "",
			keywords:    "insufficient balance",
			err:         &types.NewAPIError{Err: errors.New("insufficient balance"), StatusCode: 429},
			want:        false,
		},
		{
			name:        "nil error",
			statusCodes: "429",
			keywords:    "x",
			err:         nil,
			want:        false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShouldDisableByRule(tc.statusCodes, tc.keywords, tc.err); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
