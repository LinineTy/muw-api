// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
)

// 设置项写入后要立刻作用到运行时变量：请求策略页保存的就是这几个键。
func TestRateLimitRetryBackoffOptionsApplyToRuntime(t *testing.T) {
	previousOptionMap := common.OptionMap
	if common.OptionMap == nil {
		common.OptionMap = map[string]string{}
	}
	previous := []any{
		common.RateLimitRetryBackoffEnabled,
		common.RateLimitRetryBackoffBaseMS,
		common.RateLimitRetryBackoffMaxMS,
		common.RateLimitRetryBackoffJitterPct,
	}
	t.Cleanup(func() {
		common.OptionMap = previousOptionMap
		common.RateLimitRetryBackoffEnabled = previous[0].(bool)
		common.RateLimitRetryBackoffBaseMS = previous[1].(int)
		common.RateLimitRetryBackoffMaxMS = previous[2].(int)
		common.RateLimitRetryBackoffJitterPct = previous[3].(int)
	})

	cases := []struct {
		key   string
		value string
		check func() bool
	}{
		{"RateLimitRetryBackoffEnabled", "false", func() bool { return !common.RateLimitRetryBackoffEnabled }},
		{"RateLimitRetryBackoffBaseMS", "1500", func() bool { return common.RateLimitRetryBackoffBaseMS == 1500 }},
		{"RateLimitRetryBackoffMaxMS", "6000", func() bool { return common.RateLimitRetryBackoffMaxMS == 6000 }},
		{"RateLimitRetryBackoffJitterPct", "10", func() bool { return common.RateLimitRetryBackoffJitterPct == 10 }},
	}
	for _, tc := range cases {
		if err := updateOptionMap(tc.key, tc.value); err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		if !tc.check() {
			t.Fatalf("%s=%s did not reach the runtime variable", tc.key, tc.value)
		}
	}
}
