// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 同维度同目标只能有一条：两条会编成同一个计数键，每次请求被扣两格 ⇒ 实际额度减半。
func TestSaveRateLimitRejectsDuplicateTarget(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, ensureModelGroupTables(db))

	_, err := SaveRateLimit(RateLimit{Scope: RateLimitScopeModel, ModelName: "m1", Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeModel, ModelName: "m1", Rpm: 9, Enabled: true})
	require.Error(t, err, "同维度同目标不该再建一条")

	// 别的目标 / 别的维度照旧能建
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeModel, ModelName: "m2", Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannel, ChannelId: 3, ModelName: "m1", UserId: 1, Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannel, ChannelId: 3, ModelName: "m1", UserId: 2, Rpm: 5, Enabled: true})
	require.NoError(t, err)

	// 改自己（带 id）不算重复：开关与改数值都走这条路
	rows, err := ListRateLimits(RateLimitScopeModel)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	rows[0].Rpm = 7
	rows[0].Enabled = false
	_, err = SaveRateLimit(rows[0])
	require.NoError(t, err)
	var got RateLimit
	require.NoError(t, db.First(&got, rows[0].Id).Error)
	require.Equal(t, 7, got.Rpm)
	require.False(t, got.Enabled)
}
