// @muw-owned
package model

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

// 渠道保存 → 分配表跟着走：补缺、删多，但**不覆盖手工关掉的那条**。
func TestSyncAssignmentsForChannelKeepsManualToggle(t *testing.T) {
	db := setupModelGroupDB(t, true)
	ch := &Channel{Id: 5, Name: "c5", Key: "sk-x", Group: "high,low", Models: "m1,m2"}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ensureModelGroupTables(db))

	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	var n int64
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&n).Error)
	require.Equal(t, int64(4), n) // high/low × m1/m2
	var groups int64
	require.NoError(t, db.Model(&ModelGroup{}).Count(&groups).Error)
	require.Equal(t, int64(2), groups) // 渠道声明的组名自动建出来

	// 手工关掉一条（"官方渠道不给用"），再保存一次渠道 —— 必须还是关的
	require.NoError(t, SetAssignmentEnabled(5, "high", "m1", false))
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	var got ChannelModelAssignment
	require.NoError(t, db.Table("channel_model_assignments AS cma").
		Select("cma.*").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Where("cma.channel_id = ? AND mg.name = ? AND cma.model_name = ?", 5, "high", "m1").
		Scan(&got).Error)
	require.False(t, got.Enabled, "渠道保存不该把手工关掉的分配重新打开")
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&n).Error)
	require.Equal(t, int64(4), n)

	// 渠道缩成 high × m1：多的要删掉
	ch.Group = "high"
	ch.Models = "m1"
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&n).Error)
	require.Equal(t, int64(1), n)
}

// 单条开关：分配表 + abilities 一起改；分配表为空时选路索引要报"不可用"（走回退）。
func TestSetAssignmentEnabledUpdatesAbilitiesAndIndex(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))

	idx, ok := LoadAssignmentIndex()
	require.True(t, ok)
	ids := append([]int{}, idx["high"]["m1"]...)
	sort.Ints(ids)
	require.Equal(t, []int{1, 2}, ids)

	require.NoError(t, SetAssignmentEnabled(1, "high", "m1", false))
	idx, ok = LoadAssignmentIndex()
	require.True(t, ok)
	require.Equal(t, []int{2}, idx["high"]["m1"])

	var ab Ability
	require.NoError(t, db.Where("channel_id = ? AND `group` = ? AND model = ?", 1, "high", "m1").First(&ab).Error)
	require.False(t, ab.Enabled, "abilities 是物化视图，必须跟着改，否则其它读 abilities 的路径会看到两件事")

	// 未知组名/不存在的分配 -> 报错而不是静默
	require.Error(t, SetAssignmentEnabled(1, "nope", "m1", false))
	require.Error(t, SetAssignmentEnabled(99, "high", "m1", false))

	// 分配表空 -> ok=false（调用方回退旧路径，绝不清空选路）
	require.NoError(t, db.Where("1 = 1").Delete(&ChannelModelAssignment{}).Error)
	_, ok = LoadAssignmentIndex()
	require.False(t, ok)
}
