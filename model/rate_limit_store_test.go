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
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannelModel, ChannelId: 3, ModelName: "m1", UserId: 1, Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannelModel, ChannelId: 3, ModelName: "m1", UserId: 2, Rpm: 5, Enabled: true})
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

// 每个维度只留自己用得上的字段：不相关的字段清零（否则列表里会显示一串无关目标），
// 必填字段缺失直接报错。
func TestSaveRateLimitKeepsOnlyScopeFields(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, db.Create(&ModelGroup{Id: 1, Name: "low", Enabled: true}).Error)

	row, err := SaveRateLimit(RateLimit{
		Scope: RateLimitScopeChannel, ChannelId: 3,
		ModelName: "m1", UserId: 9, ModelGroupId: 1, GroupName: "vip", Rpm: 5, Enabled: true,
	})
	require.NoError(t, err)
	require.Equal(t, 3, row.ChannelId)
	require.Equal(t, 0, row.UserId, "渠道维度不该留下用户")
	require.Equal(t, "", row.ModelName, "渠道维度不该留下模型")
	require.Equal(t, 0, row.ModelGroupId, "渠道维度不该留下模型组")
	require.Equal(t, "", row.GroupName, "渠道维度不该留下用户组")

	// 缺必填字段：渠道 / 用户 × 渠道 / 用户 × 模型 / 渠道 × 模型组 / 用户 × 渠道 × 模型
	for _, tc := range []RateLimit{
		{Scope: RateLimitScopeChannel, Rpm: 5},
		{Scope: RateLimitScopeUserChannel, UserId: 1, Rpm: 5},
		{Scope: RateLimitScopeUserModel, UserId: 1, Rpm: 5},
		{Scope: RateLimitScopeChannelModelGroup, ChannelId: 3, Rpm: 5},
		{Scope: RateLimitScopeUserChannelModel, UserId: 1, ChannelId: 3, Rpm: 5},
	} {
		_, err := SaveRateLimit(tc)
		require.Error(t, err, "缺字段的 %s 该被拦下", tc.Scope)
	}

	// 用户 × 渠道（不分模型）与用户 × 渠道 × 模型：两条不同的档，互不冲突
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannel, UserId: 1, ChannelId: 3, Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannelModel, UserId: 1, ChannelId: 3, ModelName: "m1", Rpm: 5, Enabled: true})
	require.NoError(t, err)
	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeUserChannel, UserId: 1, ChannelId: 3, Rpm: 9, Enabled: true})
	require.Error(t, err, "同用户同渠道不该再建一条")
}

// 桶按渠道分开算的档才能"换渠道重试"：ruleOf 用 ChannelScoped 标记它们。
func TestRuleOfMarksChannelScoped(t *testing.T) {
	for _, scope := range []string{
		RateLimitScopeChannel, RateLimitScopeChannelModel, RateLimitScopeChannelModelGroup,
		RateLimitScopeUserChannel, RateLimitScopeUserChannelModel,
	} {
		require.True(t, ruleOf(RateLimit{Scope: scope}, "M", "k", "t").ChannelScoped, scope)
	}
	for _, scope := range []string{
		RateLimitScopeModel, RateLimitScopeUser, RateLimitScopeUserGroup,
		RateLimitScopeModelGroup, RateLimitScopeUserModelGroup, RateLimitScopeUserModel,
	} {
		require.False(t, ruleOf(RateLimit{Scope: scope}, "M", "k", "t").ChannelScoped, scope)
	}
}
