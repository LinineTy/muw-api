// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

// 广场状态与"逐项体检"必须同源：渠道声明/启用、组挂载、组内勾选任何一环断了都不可展示。
func TestModelAvailabilityMirrorsSquareState(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, db.AutoMigrate(&Model{}))

	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "g1", Models: "m1", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)

	row := &Model{ModelName: "m1", Status: 1, NameRule: NameRuleExact}
	rows := []*Model{row}
	configured := map[string][]int{"m1": {1}}
	require.NoError(t, FillModelSquareStates(rows, configured, nil))

	require.Equal(t, ModelSquareVisible, row.SquareState)
	require.NotNil(t, row.Availability)
	require.Empty(t, row.Availability.Blocking)
	require.Equal(t, 1, row.Availability.DeclaredChannels)
	require.Equal(t, 1, row.Availability.EnabledChannels)
	require.Equal(t, []string{"g1"}, row.Availability.MountedGroups)
	require.Equal(t, 1, row.Availability.AssignedChannels)
	require.Equal(t, 1, row.Availability.MatchedReady)

	// 组内取消勾选 ⇒ 不可展示，缺的环节是 no_assignment
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Where("channel_id = ?", 1).Update("enabled", false).Error)
	require.NoError(t, FillModelSquareStates(rows, configured, nil))
	require.Equal(t, ModelSquareUnavailable, row.SquareState)
	require.Contains(t, row.Availability.Blocking, "no_assignment")

	// 挂载关掉 ⇒ not_mounted
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Where("channel_id = ?", 1).Update("enabled", true).Error)
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", g.Id).Update("enabled", false).Error)
	require.NoError(t, FillModelSquareStates(rows, configured, nil))
	require.Contains(t, row.Availability.Blocking, "not_mounted")
	require.Equal(t, ModelSquareUnavailable, row.SquareState)

	// 渠道停用 ⇒ no_enabled_channel
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", g.Id).Update("enabled", true).Error)
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", 1).Update("status", common.ChannelStatusManuallyDisabled).Error)
	require.NoError(t, FillModelSquareStates(rows, configured, nil))
	require.Contains(t, row.Availability.Blocking, "no_enabled_channel")
}

// 排行榜的 vendor 元数据必须覆盖已停用/已下架模型：流量可能比模型的展示状态活得更久。
func TestResolveModelMetadataForNamesIncludesDisabledRows(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, db.AutoMigrate(&Model{}, &Vendor{}))

	vendor := Vendor{Name: "Retired Vendor", Icon: "Retired"}
	require.NoError(t, db.Create(&vendor).Error)
	retired := Model{ModelName: "retired-model", VendorID: vendor.Id, NameRule: NameRuleExact}
	require.NoError(t, db.Create(&retired).Error)
	// status 带 default:1，Create 时的 0 会被省略，必须显式回写。
	require.NoError(t, db.Model(&Model{}).Where("id = ?", retired.Id).Update("status", 0).Error)

	resolved, err := ResolveModelMetadataForNames([]string{"retired-model", "missing-model"})
	require.NoError(t, err)
	require.Contains(t, resolved, "retired-model")
	require.Equal(t, vendor.Id, resolved["retired-model"].VendorID)
	require.NotContains(t, resolved, "missing-model")
}
