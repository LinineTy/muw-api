// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

// 给用户看的清单（模型广场 / 模型列表）只认"现在真的能被路由到"的：
// 渠道停用、组里没勾、挂载关掉，任何一条都该把这条能力滤掉。
func TestServableAbilityFilter(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, ensureModelGroupTables(db))

	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "ok", Key: "k1", Group: "g1", Models: "m1"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "disabled", Key: "k2", Group: "g1", Models: "m1", Status: common.ChannelStatusManuallyDisabled}).Error)
	require.NoError(t, db.Create(&Channel{Id: 3, Name: "unchecked", Key: "k3", Group: "g1", Models: "m1"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 4, Name: "mount-off", Key: "k4", Group: "g1", Models: "m2"}).Error)

	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m2", Enabled: false}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 2, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 3, ModelGroupId: g.Id, ModelName: "m1", Enabled: false}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 4, ModelGroupId: g.Id, ModelName: "m2", Enabled: true}).Error)

	// abilities 被"渠道保存"点亮成声明状态（这正是漂移的来源）
	for _, id := range []int{1, 2, 3, 4} {
		modelName := "m1"
		if id == 4 {
			modelName = "m2"
		}
		require.NoError(t, db.Create(&Ability{Group: "g1", Model: modelName, ChannelId: id, Enabled: true}).Error)
	}

	models := GetEnabledModels()
	require.Equal(t, []string{"m1"}, models)
	require.Equal(t, []string{"m1"}, GetGroupEnabledModels("g1"))

	abilities, err := GetAllEnableAbilityWithChannels()
	require.NoError(t, err)
	require.Len(t, abilities, 1)
	require.Equal(t, 1, abilities[0].ChannelId)
}
