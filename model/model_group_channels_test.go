// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 模型 × 渠道矩阵：池来自全局渠道池，挑中状态来自分配表；整集合保存后两边一致。
func TestModelGroupChannelMatrixAndSet(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, ensureModelGroupTables(db))

	require.NoError(t, db.Exec(
		"INSERT INTO channels (id, name, `key`, `group`, models) VALUES "+
			"(1,'c1','k1','g1','m1'),(2,'c2','k2','g1','m1'),(3,'c3','k3','g1','m2')").Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m2", ChannelId: 3, Enabled: true}).Error)

	group := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: group.Id, ModelName: "m1", Enabled: true}).Error)

	views, err := ModelGroupChannelMatrix(group.Id)
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Equal(t, "m1", views[0].ModelName)
	require.Len(t, views[0].Channels, 2)
	require.Equal(t, "c1", views[0].Channels[0].ChannelName)
	// 还没挑 ⇒ 全都没选中
	require.False(t, views[0].Channels[0].Enabled)
	require.False(t, views[0].Channels[1].Enabled)

	// 只挑渠道 1
	require.NoError(t, SetModelGroupModelChannels(group.Id, "m1", []int{1}))

	views, err = ModelGroupChannelMatrix(group.Id)
	require.NoError(t, err)
	require.True(t, views[0].Channels[0].Enabled)
	require.False(t, views[0].Channels[1].Enabled)

	// abilities 是仍被其它路径读的视图：关掉的那条必须跟着关
	// ⚠️ 每条断言用新会话，否则 gorm 会把上一次的 Where 叠上来
	session := func() *gorm.DB { return db.Session(&gorm.Session{NewDB: true}) }
	var off Ability
	require.NoError(t, session().Where("channel_id = ? AND `group` = ? AND model = ?", 2, "g1", "m1").First(&off).Error)
	require.False(t, off.Enabled)
	var on Ability
	require.NoError(t, session().Where("channel_id = ? AND `group` = ? AND model = ?", 1, "g1", "m1").First(&on).Error)
	require.True(t, on.Enabled)

	// 挑一个池里原本没有的渠道 ⇒ 两边都建出来
	require.NoError(t, SetModelGroupModelChannels(group.Id, "m1", []int{1, 5}))
	views, err = ModelGroupChannelMatrix(group.Id)
	require.NoError(t, err)
	require.Len(t, views[0].Channels, 3)
	require.Equal(t, 5, views[0].Channels[2].ChannelId)
	require.True(t, views[0].Channels[2].Enabled)
	var extra Ability
	require.NoError(t, session().Where("channel_id = ? AND `group` = ? AND model = ?", 5, "g1", "m1").First(&extra).Error)
	require.True(t, extra.Enabled)
}

// 挂载了但全局池里没有任何渠道：矩阵必须给空切片而不是 nil。
// JSON 里 nil 会变成 null，前端 row.channels.filter 直接抛错把整页打崩。
func TestModelGroupChannelMatrixEmptyPoolIsEmptySlice(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, ensureModelGroupTables(db))

	group := ModelGroup{Name: "g2", DisplayName: "g2", Enabled: true}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: group.Id, ModelName: "orphan", Enabled: true}).Error)

	views, err := ModelGroupChannelMatrix(group.Id)
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.NotNil(t, views[0].Channels)
	require.Empty(t, views[0].Channels)
}
