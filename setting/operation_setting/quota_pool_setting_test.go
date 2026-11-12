// @muw-owned
package operation_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 档位配置走 option 的扁平键（quota_pool_setting.activity_tiers），值是一段 JSON 文本。
// 这个测试钉住"能存成 JSON、能读回结构体"，避免前端配了档位而后端读不到。
func TestQuotaPoolActivitySettingRoundTrip(t *testing.T) {
	setting := GetQuotaPoolSetting()
	prev := *setting
	t.Cleanup(func() { *setting = prev })

	setting.ActivityTiers = []ActivityTier{{MinDays: 3, Rate: 0.5}, {MinDays: 7, Rate: 1}}
	setting.DefaultRate = 0.25

	flat, err := config.ConfigToMap(setting)
	require.NoError(t, err)
	require.JSONEq(t, `[{"min_days":3,"rate":0.5},{"min_days":7,"rate":1}]`, flat["activity_tiers"])
	assert.Equal(t, "0.25", flat["default_rate"])

	// 反向：按前端写入的形态还原。
	setting.ActivityTiers = nil
	setting.DefaultRate = 0
	require.NoError(t, config.UpdateConfigFromMap(setting, map[string]string{
		"activity_tiers": `[{"min_days":3,"rate":0.5},{"min_days":7,"rate":1}]`,
		"default_rate":   "0.25",
	}))
	require.Len(t, setting.ActivityTiers, 2)
	assert.Equal(t, 7, setting.ActivityTiers[1].MinDays)
	assert.Equal(t, 1.0, setting.ActivityTiers[1].Rate)
	assert.Equal(t, 0.25, setting.DefaultRate)
}
