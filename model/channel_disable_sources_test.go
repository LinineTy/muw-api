// @muw-owned
package model

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupDisableSourcesTestDB(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}, &Account{}, &ChannelAccount{}))
	for _, m := range []any{&Channel{}, &Ability{}, &Account{}, &ChannelAccount{}} {
		require.NoError(t, DB.Where("1 = 1").Delete(m).Error)
	}
}

func newDisableSourcesTestChannel(t *testing.T, status int, reason string) *Channel {
	t.Helper()
	channel := &Channel{Name: "c", Key: "k", Status: status}
	if reason != "" {
		channel.SetOtherInfo(map[string]any{"status_reason": reason})
	}
	require.NoError(t, DB.Create(channel).Error)
	return channel
}

func reloadChannel(t *testing.T, id int) *Channel {
	t.Helper()
	channel, err := GetChannelById(id, false)
	require.NoError(t, err)
	require.NotNil(t, channel)
	return channel
}

// 取并集：两条来源同时按着，摘一条还停着，摘完才启用。
func TestChannelDisableSourcesUnion(t *testing.T) {
	setupDisableSourcesTestDB(t)
	channel := newDisableSourcesTestChannel(t, common.ChannelStatusEnabled, "")

	require.True(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceAccount(7), "coding plan quota exhausted", 0))
	require.True(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceGuard("peak"), "模型自动禁用：高峰", 0))

	got := reloadChannel(t, channel.Id)
	assert.Equal(t, common.ChannelStatusAutoDisabled, got.Status)
	assert.Len(t, got.ChannelDisableSources(), 2)

	// 规则放行：账户那条还按着，渠道不能亮（这正是原来的漏洞）
	require.True(t, ClearChannelDisableSource(channel.Id, ChannelDisableSourceGuard("peak")))
	got = reloadChannel(t, channel.Id)
	assert.Equal(t, common.ChannelStatusAutoDisabled, got.Status)
	assert.Len(t, got.ChannelDisableSources(), 1)

	// 账户恢复：集合空了才真正启用
	require.True(t, ClearChannelDisableSource(channel.Id, ChannelDisableSourceAccount(7)))
	got = reloadChannel(t, channel.Id)
	assert.Equal(t, common.ChannelStatusEnabled, got.Status)
	assert.Empty(t, got.ChannelDisableSources())
}

// 人工停用的渠道归人管：自动化写不进、也摘不掉。
func TestChannelDisableSourcesRespectManualDisable(t *testing.T) {
	setupDisableSourcesTestDB(t)
	channel := newDisableSourcesTestChannel(t, common.ChannelStatusManuallyDisabled, "manual operation")

	assert.False(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceAccount(7), "coding plan quota exhausted", 0))
	assert.False(t, ClearChannelDisableSource(channel.Id, ChannelDisableSourceAccount(7)))

	got := reloadChannel(t, channel.Id)
	assert.Equal(t, common.ChannelStatusManuallyDisabled, got.Status)
	assert.Equal(t, "manual operation", got.GetOtherInfo()["status_reason"])
}

// 人工启用优先：清掉全部来源，并记下覆盖时间。
func TestEnableChannelManuallyClearsSources(t *testing.T) {
	setupDisableSourcesTestDB(t)
	channel := newDisableSourcesTestChannel(t, common.ChannelStatusEnabled, "")
	require.True(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceAccount(7), "coding plan quota exhausted", 0))
	require.True(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceGuard("peak"), "模型自动禁用：高峰", 0))

	require.True(t, EnableChannelManually(channel.Id))
	got := reloadChannel(t, channel.Id)
	assert.Equal(t, common.ChannelStatusEnabled, got.Status)
	assert.Empty(t, got.ChannelDisableSources())
	_, ok := int64FromOtherInfo(got.GetOtherInfo()[channelAutomationOverrideKey])
	assert.True(t, ok, "覆盖时间必须落库")

	// 本轮条件命中期间不再按回（episodeStart 早于覆盖时间）
	assert.False(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceGuard("peak"), "模型自动禁用：高峰", 100))
	// 条件解除后重新命中（新一轮的起点晚于覆盖时间）才重新按上
	assert.True(t, SetChannelDisableSource(channel.Id, ChannelDisableSourceGuard("peak"), "模型自动禁用：高峰", common.GetTimestamp()+1))
	assert.Equal(t, common.ChannelStatusAutoDisabled, reloadChannel(t, channel.Id).Status)
}

// 迁移：旧的一个原因折成一条来源，规则那条落成占位交给对账任务收拾。
func TestMigrateChannelDisableSources(t *testing.T) {
	setupDisableSourcesTestDB(t)

	quota := newDisableSourcesTestChannel(t, common.ChannelStatusAutoDisabled, "coding plan quota exhausted")
	quota.AccountId = 7
	require.NoError(t, DB.Model(&Channel{}).Where("id = ?", quota.Id).Update("account_id", 7).Error)

	rule := newDisableSourcesTestChannel(t, common.ChannelStatusAutoDisabled, "模型自动禁用：高峰")
	relay := newDisableSourcesTestChannel(t, common.ChannelStatusAutoDisabled, "All keys are disabled")

	require.NoError(t, migrateChannelDisableSources(DB))

	gotQuota := reloadChannel(t, quota.Id)
	assert.Equal(t, map[string]string{"account:7": "coding plan quota exhausted"}, gotQuota.ChannelDisableSources())

	gotRule := reloadChannel(t, rule.Id)
	assert.Equal(t, map[string]string{"guard:legacy": "模型自动禁用：高峰"}, gotRule.ChannelDisableSources())

	gotRelay := reloadChannel(t, relay.Id)
	assert.Empty(t, gotRelay.ChannelDisableSources(), "relay 那套按 key 级工作，不进集合")
	assert.Equal(t, common.ChannelStatusAutoDisabled, gotRelay.Status)

	// 幂等：再跑一次不改动
	before, err := json.Marshal(reloadChannel(t, quota.Id).GetOtherInfo())
	require.NoError(t, err)
	require.NoError(t, migrateChannelDisableSources(DB))
	after, err := json.Marshal(reloadChannel(t, quota.Id).GetOtherInfo())
	require.NoError(t, err)
	assert.JSONEq(t, string(before), string(after))
}
