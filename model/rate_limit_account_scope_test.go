// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 账户级限速：account 按账户整体命中，account_model 还要模型对得上；
// 两者都是"这一条路满了就换路"的桶（ChannelScoped），换渠道/换账户值得重试。
func TestAccountRateLimitRules(t *testing.T) {
	rateLimitCacheLock.Lock()
	old := rateLimitRows
	rateLimitRows = []RateLimit{
		{Id: 1, Scope: RateLimitScopeAccount, AccountId: 7, Concurrency: 10, Enabled: true},
		{Id: 2, Scope: RateLimitScopeAccountModel, AccountId: 7, ModelName: "m1", Rpm: 60, Enabled: true},
		{Id: 3, Scope: RateLimitScopeAccount, AccountId: 8, Rpm: 1, Enabled: true},
	}
	rateLimitCacheLock.Unlock()
	defer func() {
		rateLimitCacheLock.Lock()
		rateLimitRows = old
		rateLimitCacheLock.Unlock()
	}()

	rules := AccountRateLimitRules(7, "m1")
	require.Len(t, rules, 2)
	require.Equal(t, 10, rules[0].Concurrency)
	require.True(t, rules[0].ChannelScoped)
	require.NotEqual(t, rules[0].Key, rules[1].Key, "账户整体与账户×模型必须是两个计数键")

	// 模型对不上时只剩账户整体那一档
	rules = AccountRateLimitRules(7, "m2")
	require.Len(t, rules, 1)
	require.Equal(t, RateLimitScopeAccount, rules[0].Scope)

	// 别的账户不命中
	require.Len(t, AccountRateLimitRules(9, "m1"), 0)
	// 没有账户（渠道自身 key 列）时不判
	require.Len(t, AccountRateLimitRules(0, "m1"), 0)
}

// 保存：账户维度必须点名账户；无关字段清掉；同账户同模型只能有一条。
func TestSaveRateLimitAccountScope(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, ensureModelGroupTables(db))

	_, err := SaveRateLimit(RateLimit{Scope: RateLimitScopeAccount, AccountId: 3,
		ChannelId: 11, UserId: 5, Concurrency: 10, Enabled: true})
	require.NoError(t, err)

	var got RateLimit
	require.NoError(t, db.Where("scope = ?", RateLimitScopeAccount).First(&got).Error)
	require.Equal(t, 3, got.AccountId)
	require.Zero(t, got.ChannelId, "账户维度不该保留渠道字段")
	require.Zero(t, got.UserId)

	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeAccount, AccountId: 3, Rpm: 30, Enabled: true})
	require.Error(t, err, "同账户同维度不该再建一条")

	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeAccountModel, AccountId: 3, ModelName: "m1", Rpm: 30, Enabled: true})
	require.NoError(t, err)

	_, err = SaveRateLimit(RateLimit{Scope: RateLimitScopeAccountModel, ModelName: "m1", Rpm: 30, Enabled: true})
	require.Error(t, err, "账户×模型必须点名账户")
}
