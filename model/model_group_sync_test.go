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
	db := setupModelGroupDB(t, true)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "high", Models: "m1"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "c2", Key: "k2", Group: "high", Models: "m1"}).Error)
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

// 取消挂载 = 真的不再服务：分配表与 abilities 一起关；回勾 = 重新服务；
// 清单没变的那条模型，手工关掉的单条分配不受影响。
func TestSetModelGroupModelNamesDrivesServing(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Group: "high", Models: "m1,m2"}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m2", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))

	var group ModelGroup
	require.NoError(t, db.Where("name = ?", "high").First(&group).Error)

	// 取消挂载 m2
	require.NoError(t, SetModelGroupModelNames(group.Id, []string{"m1"}))
	idx, ok := LoadAssignmentIndex()
	require.True(t, ok)
	_, served := idx["high"]["m2"]
	require.False(t, served, "取消挂载后不该再被选路")
	var ab Ability
	require.NoError(t, db.Where("`group` = ? AND model = ?", "high", "m2").First(&ab).Error)
	require.False(t, ab.Enabled, "abilities 是物化视图，必须跟着关")

	// 手工关掉 m1 在这条渠道上的分配（"这个渠道不给用"），m1 一直挂在清单里
	require.NoError(t, SetAssignmentEnabled(1, "high", "m1", false))

	// 回勾 m2：重新服务；m1 的手工开关不该被顺手打开
	require.NoError(t, SetModelGroupModelNames(group.Id, []string{"m1", "m2"}))
	idx, ok = LoadAssignmentIndex()
	require.True(t, ok)
	ids := append([]int{}, idx["high"]["m2"]...)
	require.Equal(t, []int{1}, ids, "回勾后要重新服务")
	_, served = idx["high"]["m1"]
	require.False(t, served, "清单没变的那条模型，手工关掉的分配不该被打开")
}

// 渠道声明供货 → 挂载清单跟着走（双向）：模型组页的「模型数」读的就是这张表，
// 渠道不再供某个模型时，这个组的挂载行一起消失（没有渠道的模型不该留在组里）。
func TestSyncAssignmentsForChannelMountsModels(t *testing.T) {
	db := setupModelGroupDB(t, true)
	ch := &Channel{Id: 7, Name: "c7", Key: "sk-y", Group: "high", Models: "m1,m2"}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ensureModelGroupTables(db))

	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	var group ModelGroup
	require.NoError(t, db.Where("name = ?", "high").First(&group).Error)

	var mounts int64
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", group.Id).Count(&mounts).Error)
	require.Equal(t, int64(2), mounts, "渠道声明的模型要挂进该组")

	// 渠道再保存一次（且不再声明 m2）：m2 连挂载一起走；挂载清单由分配表派生，
	// 手工塞进来的、没有渠道服务的行（manual）也在同一次对账里被清掉
	require.NoError(t, db.Create(&ModelGroupModel{ModelGroupId: group.Id, ModelName: "manual", Enabled: true}).Error)
	ch.Models = "m1"
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ?", group.Id).Count(&mounts).Error)
	require.Equal(t, int64(1), mounts, "m2 与无渠道的 manual 都不该留")

	var m2Count int64
	require.NoError(t, db.Model(&ModelGroupModel{}).Where("model_group_id = ? AND model_name = ?", group.Id, "m2").Count(&m2Count).Error)
	require.Equal(t, int64(0), m2Count)

	// 分配该删的还是要删（挂载与分配是两回事）
	var assignments int64
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Where("channel_id = ?", ch.Id).Count(&assignments).Error)
	require.Equal(t, int64(1), assignments)
}

// 存量拼写与渠道声明只差大小写：唯一索引在 MySQL 上是 ci 的（idx_cma_triple / idx_mgm_pair），
// 两者在库里是同一条 ⇒ 必须认出来并把写法收敛到渠道声明，而不是再插一条（生产上就是 1062）。
func TestSyncAssignmentsForChannelConvergesModelNameCase(t *testing.T) {
	db := setupModelGroupDB(t, true)
	ch := &Channel{Id: 7, Name: "c7", Key: "sk-c7", Group: "entirety", Models: "Mimo-V2.6-Flash"}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))

	var assigns int64
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&assigns).Error)
	require.Equal(t, int64(1), assigns)

	// 渠道侧改成官方写法，再保存一次
	ch.Models = "MiMo-V2.6-Flash"
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&assigns).Error)
	require.Equal(t, int64(1), assigns, "只差大小写的同名模型不该再插一条")

	var got ChannelModelAssignment
	require.NoError(t, db.Where("channel_id = ?", 7).First(&got).Error)
	require.Equal(t, "MiMo-V2.6-Flash", got.ModelName, "存量写法要跟着渠道声明收敛")
	require.True(t, got.Enabled)

	var mounts []ModelGroupModel
	require.NoError(t, db.Find(&mounts).Error)
	require.Len(t, mounts, 1, "挂载清单同样只该有一条")
	require.Equal(t, "MiMo-V2.6-Flash", mounts[0].ModelName)
}

// 同一份声明里写了只差大小写的两个同名模型：库里认它们是同一条，只能落一条。
func TestSyncAssignmentsForChannelDedupesModelNameCase(t *testing.T) {
	db := setupModelGroupDB(t, true)
	ch := &Channel{Id: 8, Name: "c8", Key: "sk-c8", Group: "entirety", Models: "MiMo-V2.6-Flash,mimo-v2.6-flash"}
	require.NoError(t, db.Create(ch).Error)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, SyncAssignmentsForChannel(nil, ch))

	var assigns int64
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&assigns).Error)
	require.Equal(t, int64(1), assigns)
	var mounts int64
	require.NoError(t, db.Model(&ModelGroupModel{}).Count(&mounts).Error)
	require.Equal(t, int64(1), mounts)
}
