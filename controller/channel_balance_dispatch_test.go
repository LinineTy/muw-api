// @muw-owned
package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// balanceUpdaterByBaseURL 是「没有渠道类型的按量厂商」唯一的入口：认错了就等于永远
// 查不到余额（会掉回 OpenAI 的 billing 接口）。这几条用例同时钉住两点：
//   - 四个已知 host 都能命中；
//   - 普通地址（含 OpenAI 默认地址）不命中，保持既有行为。
func TestBalanceUpdaterByBaseURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want bool
	}{
		{"xai", "https://api.x.ai", true},
		{"xai with path", "https://api.x.ai/v1", true},
		{"stepfun", "https://api.stepfun.com/v1", true},
		{"deepinfra", "https://api.deepinfra.com/v1/openai", true},
		{"vercel gateway", "https://ai-gateway.vercel.sh/v1", true},
		// 本来只有渠道类型的 3 家：挂地址后，用 OpenAI/custom 类型接入也能查余额。
		{"siliconflow cn", "https://api.siliconflow.cn/v1", true},
		{"siliconflow com", "https://api.siliconflow.com/v1", true},
		{"deepseek", "https://api.deepseek.com", true},
		{"moonshot cn", "https://api.moonshot.cn/v1", true},
		{"moonshot ai", "https://api.moonshot.ai/v1", true},
		{"case insensitive", "https://API.X.AI/v1", true},
		{"openai default", "https://api.openai.com", false},
		{"empty", "", false},
		{"unrelated proxy", "https://relay.example.com/v1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			updater := balanceUpdaterByBaseURL(tc.url)
			if tc.want {
				assert.NotNil(t, updater)
				return
			}
			assert.Nil(t, updater)
		})
	}
}
