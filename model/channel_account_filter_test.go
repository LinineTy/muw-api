// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 账户筛选命中「该账户参与的渠道」：任一启用绑定，或没有启用绑定时回落的 channels.account_id。
// 停用绑定不算参与；未绑定渠道单独由 none 筛出。
func TestApplyChannelAccountFilter(t *testing.T) {
	setupChannelAccountTestDB(t)

	accA := newTestAccount(t, "filter-acc-a")
	accB := newTestAccount(t, "filter-acc-b")

	boundA := &Channel{Name: "filter-bound-a", Key: "k", Status: common.ChannelStatusEnabled}
	boundB := &Channel{Name: "filter-bound-b", Key: "k", Status: common.ChannelStatusEnabled}
	boundBoth := &Channel{Name: "filter-bound-both", Key: "k", Status: common.ChannelStatusEnabled}
	legacy := &Channel{Name: "filter-legacy", Key: "k", Status: common.ChannelStatusEnabled, AccountId: accA.Id}
	unbound := &Channel{Name: "filter-unbound", Key: "k", Status: common.ChannelStatusEnabled}
	for _, ch := range []*Channel{boundA, boundB, boundBoth, legacy, unbound} {
		require.NoError(t, DB.Create(ch).Error)
	}

	require.NoError(t, BindChannelAccountWithDB(DB, boundA.Id, accA.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, boundB.Id, accB.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, boundBoth.Id, accA.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, boundBoth.Id, accB.Id, 1))
	// 停用绑定不参与筛选
	disabled := &Channel{Name: "filter-disabled-binding", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(disabled).Error)
	require.NoError(t, DB.Create(&ChannelAccount{ChannelId: disabled.Id, AccountId: accA.Id, Enabled: false, AccountOrder: 0}).Error)

	names := func(filter ChannelAccountFilter) []string {
		t.Helper()
		var channels []*Channel
		require.NoError(t, ApplyChannelAccountFilter(DB.Model(&Channel{}), filter).Order("id asc").Find(&channels).Error)
		out := make([]string, 0, len(channels))
		for _, ch := range channels {
			out = append(out, ch.Name)
		}
		return out
	}

	assert.Equal(t, []string{"filter-bound-a", "filter-bound-both", "filter-legacy"}, names(ChannelAccountFilter{AccountIds: []int{accA.Id}}))
	assert.Equal(t, []string{"filter-bound-b", "filter-bound-both"}, names(ChannelAccountFilter{AccountIds: []int{accB.Id}}))
	// 只有停用绑定的渠道在列表里同样显示「无账户」，所以它也归在未绑定这一类。
	// 多选：两个账户并集，顺序按渠道名的稳定排序。
	assert.Equal(t, []string{"filter-bound-a", "filter-bound-b", "filter-bound-both", "filter-legacy"}, names(ChannelAccountFilter{AccountIds: []int{accA.Id, accB.Id}}))
	assert.Equal(t, []string{"filter-unbound", "filter-disabled-binding"}, names(ChannelAccountFilter{Unbound: true}))
	assert.Len(t, names(ChannelAccountFilter{}), 6)
}

// 按账户名排序时，没有账户的渠道排成空串：asc 在最前、desc 在最后。
func TestChannelSortByAccountName(t *testing.T) {
	setupChannelAccountTestDB(t)

	accZ := newTestAccount(t, "zzz-container")
	accA := newTestAccount(t, "aaa-container")

	chZ := &Channel{Name: "sort-z", Key: "k", Status: common.ChannelStatusEnabled}
	chA := &Channel{Name: "sort-a", Key: "k", Status: common.ChannelStatusEnabled}
	chNone := &Channel{Name: "sort-none", Key: "k", Status: common.ChannelStatusEnabled}
	for _, ch := range []*Channel{chZ, chA, chNone} {
		require.NoError(t, DB.Create(ch).Error)
	}
	require.NoError(t, BindChannelAccountWithDB(DB, chZ.Id, accZ.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, chA.Id, accA.Id, 0))

	find := func(order string) []string {
		t.Helper()
		var channels []*Channel
		options := NewChannelSortOptions("account", order, false)
		require.NoError(t, options.Apply(DB.Model(&Channel{})).Find(&channels).Error)
		out := make([]string, 0, len(channels))
		for _, ch := range channels {
			out = append(out, ch.Name)
		}
		return out
	}

	assert.Equal(t, []string{"sort-none", "sort-a", "sort-z"}, find("asc"))
	assert.Equal(t, []string{"sort-z", "sort-a", "sort-none"}, find("desc"))
}
