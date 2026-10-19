// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newBidirectionalGroup(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupModelGroupDB(t, true)
	require.NoError(t, ensureModelGroupTables(db))
	return db
}

// 挂载清单跟分配表双向对齐：没有分配行的挂载删掉，有分配行却没挂载的补回来。
func TestReconcileModelGroupMountsIsBidirectional(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)

	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "ghost", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m2", Enabled: true}).Error)

	require.NoError(t, ReconcileModelGroupMountsForGroups(db, []int{g.Id}))

	var names []string
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", g.Id).
		Order("model_name").Pluck("model_name", &names).Error)
	require.Equal(t, []string{"m1", "m2"}, names)
}

// 两个渠道供同一个模型：删一个还留着，删到最后一个才回收挂载行。
func TestDeleteAssignmentsPrunesMountsWhenLastServerGoes(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 2, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)

	require.NoError(t, DeleteAssignmentsForChannel(db, 1))
	var mounts int64
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", g.Id).Count(&mounts).Error)
	require.Equal(t, int64(1), mounts, "还有渠道供着，挂载不能删")

	require.NoError(t, DeleteAssignmentsForChannel(db, 2))
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", g.Id).Count(&mounts).Error)
	require.Equal(t, int64(0), mounts, "最后一个渠道没了，挂载跟着走")
}

// 挂载开关要真的挡住选路索引；关掉再打开，渠道分配原样还在。
func TestAssignmentIndexHonorsMountSwitch(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: false}).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "g1", Models: "m1"}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)

	index, ok := LoadAssignmentIndex()
	require.True(t, ok)
	require.Empty(t, index["g1"]["m1"])

	require.NoError(t, SetModelGroupModelEnabled(g.Id, "m1", true))
	index, ok = LoadAssignmentIndex()
	require.True(t, ok)
	require.Equal(t, []int{1}, index["g1"]["m1"])

	var cma int64
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Where("model_group_id = ? AND model_name = ?", g.Id, "m1").Count(&cma).Error)
	require.Equal(t, int64(1), cma, "开关只管挂载，不动渠道分配")
}

// 重复设置同一个状态不该报错（MySQL 同值更新 RowsAffected=0，不能拿它判存在性）。
func TestSetModelGroupModelEnabledIsIdempotent(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)

	require.NoError(t, SetModelGroupModelEnabled(g.Id, "m1", true))
	require.NoError(t, SetModelGroupModelEnabled(g.Id, "m1", false))
	require.NoError(t, SetModelGroupModelEnabled(g.Id, "m1", false))
	require.Error(t, SetModelGroupModelEnabled(g.Id, "missing", false))
}

// 声明即授权：渠道没声明这个组，分配行不许生效，也不许出现在矩阵里。
func TestCrossGroupAssignmentsDoNotServe(t *testing.T) {
	db := newBidirectionalGroup(t)
	g1 := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	g2 := ModelGroup{Name: "g2", DisplayName: "g2", Enabled: true}
	require.NoError(t, db.Create(&g1).Error)
	require.NoError(t, db.Create(&g2).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "g1", Models: "m1"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "c2", Key: "k2", Group: "g2", Models: "m1"}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g1.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g2", Model: "m1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g1.Id, ModelName: "m1", Enabled: true}).Error)
	// 越权行：渠道 2 只声明 g2，却在 g1 留了分配
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 2, ModelGroupId: g1.Id, ModelName: "m1", Enabled: true}).Error)

	index, ok := LoadAssignmentIndex()
	require.True(t, ok)
	require.Equal(t, []int{1}, index["g1"]["m1"], "越权渠道不许进选路索引")

	views, err := ModelGroupChannelMatrix(g1.Id)
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Len(t, views[0].Channels, 1)
	require.Equal(t, 1, views[0].Channels[0].ChannelId, "矩阵池里不许出现没声明本组的渠道")
}

// 对账清掉越权/残留绑定，并连带回收因此失去最后一条分配的挂载。
func TestReconcileAuthorizedBindings(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "g1", Models: "m1"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "c2", Key: "k2", Group: "g2", Models: "orphan"}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "orphan", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 1, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 2, ModelGroupId: g.Id, ModelName: "orphan", Enabled: true}).Error)
	require.NoError(t, db.Create(&ChannelModelAssignment{ChannelId: 90, ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "g1", Model: "m1", ChannelId: 90, Enabled: true}).Error)

	require.NoError(t, ReconcileAuthorizedBindings(db))

	var cma []ChannelModelAssignment
	require.NoError(t, db.Find(&cma).Error)
	require.Len(t, cma, 1)
	require.Equal(t, 1, cma[0].ChannelId)

	var abil []Ability
	require.NoError(t, db.Find(&abil).Error)
	require.Empty(t, abil, "越权/失效的能力行应被清掉")

	var mounts []ModelGroupModel
	require.NoError(t, db.Order("model_name").Find(&mounts).Error)
	require.Len(t, mounts, 1)
	require.Equal(t, "m1", mounts[0].ModelName)
}

// 保存组内渠道勾选时，渠道本身停用的不能被 abilities 点亮：
// 否则模型广场会把这个"打不了"的组合又列出来（历史上就这么复活过）。
func TestAssignmentSaveDoesNotLightDisabledChannel(t *testing.T) {
	db := newBidirectionalGroup(t)
	g := ModelGroup{Name: "g1", DisplayName: "g1", Enabled: true}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "off", Key: "k1", Group: "g1", Models: "m1",
		Status: common.ChannelStatusManuallyDisabled}).Error)
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: g.Id, ModelName: "m1", Enabled: true}).Error)

	require.NoError(t, SetModelGroupModelChannels(g.Id, "m1", []int{1}))

	var ab Ability
	require.NoError(t, db.Where("channel_id = ? AND `group` = ? AND model = ?", 1, "g1", "m1").First(&ab).Error)
	require.False(t, ab.Enabled, "停用渠道不该被点亮")

	var cma ChannelModelAssignment
	require.NoError(t, db.Where("channel_id = ? AND model_group_id = ? AND model_name = ?", 1, g.Id, "m1").First(&cma).Error)
	require.True(t, cma.Enabled, "勾选本身要保留，渠道恢复后能直接生效")
}
