// @muw-owned
package model

import (
	"testing"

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
