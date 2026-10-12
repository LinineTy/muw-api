// @muw-owned
package model

import (
	"os"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupModelGroupDB(t *testing.T, withChannels bool) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	models := []any{&Ability{}}
	if withChannels {
		models = append(models, &Channel{})
	}
	require.NoError(t, db.AutoMigrate(models...))
	prev, prevLog := DB, LOG_DB
	DB, LOG_DB = db, db
	t.Cleanup(func() { DB, LOG_DB = prev, prevLog })
	return db
}

// 回填把 abilities 反建成"模型组 / 挂载 / 渠道分配"，且影子比对为 0 差异。
func TestModelGroupBackfillMatchesLegacyAbilities(t *testing.T) {
	db := setupModelGroupDB(t, false)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "DeepSeek-V4.1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "DeepSeek-V4.1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "low", Model: "DeepSeek-V4.1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "low", Model: "gpt-x", ChannelId: 2, Enabled: true}).Error)

	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))

	var groups []ModelGroup
	require.NoError(t, db.Order("name").Find(&groups).Error)
	require.Len(t, groups, 2)
	require.Equal(t, "high", groups[0].Name)
	require.Equal(t, "low", groups[1].Name)
	require.True(t, groups[0].Enabled)

	var byName = map[string]int{}
	for _, g := range groups {
		byName[g.Name] = g.Id
	}
	var pairs []ModelGroupModel
	require.NoError(t, db.Find(&pairs).Error)
	require.Len(t, pairs, 3) // high×DeepSeek-V4.1 / low×DeepSeek-V4.1 / low×gpt-x

	var assigns []ChannelModelAssignment
	require.NoError(t, db.Where("enabled = ?", true).Find(&assigns).Error)
	require.Len(t, assigns, 4)

	diffs, err := ShadowCompareAssignments(db)
	require.NoError(t, err)
	require.Empty(t, diffs, "回填后新旧两条路径应当完全一致：%+v", diffs)

	// 幂等：再回填一次不应重复建
	require.NoError(t, BackfillModelGroupsFromLegacy(db))
	var groupCount, pairCount, assignCount int64
	require.NoError(t, db.Model(&ModelGroup{}).Count(&groupCount).Error)
	require.NoError(t, db.Model(&ModelGroupModel{}).Count(&pairCount).Error)
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&assignCount).Error)
	require.Equal(t, int64(2), groupCount)
	require.Equal(t, int64(3), pairCount)
	require.Equal(t, int64(4), assignCount)

	// 关掉一条分配（"官方渠道不给用"）⇒ 影子比对必须报出这一处差异
	require.NoError(t, db.Model(&ChannelModelAssignment{}).
		Where("channel_id = ? AND model_group_id = ? AND model_name = ?", 1, byName["high"], "DeepSeek-V4.1").
		Update("enabled", false).Error)
	diffs, err = ShadowCompareAssignments(db)
	require.NoError(t, err)
	require.Len(t, diffs, 1)
	require.Equal(t, "high", diffs[0].Group)
	require.Equal(t, "DeepSeek-V4.1", diffs[0].Model)
	require.Equal(t, []int{1, 2}, diffs[0].Legacy)
	require.Equal(t, []int{2}, diffs[0].Next)
}

// 组名也来自渠道上那个逗号列表（只声明、没展开成 abilities 的组也要建出来）。
func TestModelGroupBackfillReadsChannelGroupList(t *testing.T) {
	db := setupModelGroupDB(t, true)
	require.NoError(t, db.Exec("INSERT INTO channels (id, name, `key`, `group`, models) VALUES (1, 'c1', 'sk-x', 'high,low', 'm1')").Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 1, Enabled: true}).Error)

	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))

	var groups []ModelGroup
	require.NoError(t, db.Order("name").Find(&groups).Error)
	require.Len(t, groups, 2)
	require.Equal(t, "high", groups[0].Name)
	require.Equal(t, "low", groups[1].Name)
	require.Empty(t, db.Where("model_group_id = ?", groups[1].Id).Find(&[]ModelGroupModel{}).Error) // low 没有挂载
}

// 真实库影子比对：只在显式给出一个**副本**的路径时跑（绝不要指向在用的库）。
func TestModelGroupShadowAgainstDB(t *testing.T) {
	path := os.Getenv("MUW_SHADOW_DB")
	if path == "" {
		t.Skip("MUW_SHADOW_DB 未设置（请指向一份数据库副本）")
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))
	diffs, err := ShadowCompareAssignments(db)
	require.NoError(t, err)
	var groups, assigns int64
	require.NoError(t, db.Model(&ModelGroup{}).Count(&groups).Error)
	require.NoError(t, db.Model(&ChannelModelAssignment{}).Count(&assigns).Error)
	t.Logf("影子比对：模型组 %d，渠道分配 %d，差异 %d", groups, assigns, len(diffs))
	for i, d := range diffs {
		if i >= 10 {
			break
		}
		t.Logf("  差异 组=%s 模型=%s 旧=%v 新=%v", d.Group, d.Model, d.Legacy, d.Next)
	}
	require.Empty(t, diffs, "影子比对必须 0 差异")
}

// ── 旧清单 → 用户组可用模型组（一次性回填）──────────────────────

func setupUserGroupBackfillDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Option{}))
	require.NoError(t, ensureModelGroupTables(db))
	prev, prevLog := DB, LOG_DB
	DB, LOG_DB = db, db
	t.Cleanup(func() { DB, LOG_DB = prev, prevLog })
	return db
}

// 旧清单里的名字两边都建一份：模型组各一条，真实用户组拿到整份可用集。
func TestBackfillUserGroupModelGroupsFromLegacyCopiesTheList(t *testing.T) {
	db := setupUserGroupBackfillDB(t)
	require.NoError(t, db.Create(&User{Username: "a", Group: "tier0", AffCode: "aff-a"}).Error)
	require.NoError(t, db.Create(&User{Username: "b", Group: "svip", AffCode: "aff-b"}).Error)
	require.NoError(t, writeOptionValue(db, "UserUsableGroups", `{"default":"默认分组","low":"","high":""}`))

	require.NoError(t, BackfillUserGroupModelGroupsFromLegacy(db))

	var groups []ModelGroup
	require.NoError(t, db.Order("name").Find(&groups).Error)
	names := make([]string, 0, len(groups))
	for _, g := range groups {
		names = append(names, g.Name)
	}
	require.Equal(t, []string{"default", "high", "low", "svip", "tier0"}, names)

	var assigns []UserGroupModelGroup
	require.NoError(t, db.Find(&assigns).Error)
	require.Len(t, assigns, 8) // 2 个用户组 × （3 个清单名 + 自己）
}

// 「额外可见」的 ± 补丁照旧生效：-: 移除、+: 追加。
func TestBackfillUserGroupModelGroupsFromLegacyHonorsSpecialPatches(t *testing.T) {
	db := setupUserGroupBackfillDB(t)
	require.NoError(t, db.Create(&User{Username: "a", Group: "tier0", AffCode: "aff-a"}).Error)
	require.NoError(t, writeOptionValue(db, "UserUsableGroups", `{"default":"","low":""}`))
	require.NoError(t, writeOptionValue(db, "group_ratio_setting.group_special_usable_group", `{"tier0":{"-:low":"","+:high":""}}`))

	require.NoError(t, BackfillUserGroupModelGroupsFromLegacy(db))

	var groups []ModelGroup
	require.NoError(t, db.Find(&groups).Error)
	byId := map[int]string{}
	for _, g := range groups {
		byId[g.Id] = g.Name
	}
	var assigns []UserGroupModelGroup
	require.NoError(t, db.Find(&assigns).Error)
	pairs := map[string]bool{}
	for _, a := range assigns {
		pairs[a.UserGroup+"->"+byId[a.ModelGroupId]] = true
	}
	require.True(t, pairs["tier0->default"])
	require.True(t, pairs["tier0->high"])
	require.False(t, pairs["tier0->low"])
}

// 一次性：跑过之后，管理员删掉的分配不会被回填加回来。
func TestBackfillUserGroupModelGroupsFromLegacyRunsOnce(t *testing.T) {
	db := setupUserGroupBackfillDB(t)
	require.NoError(t, db.Create(&User{Username: "a", Group: "tier0", AffCode: "aff-a"}).Error)
	require.NoError(t, writeOptionValue(db, "UserUsableGroups", `{"default":""}`))
	require.NoError(t, BackfillUserGroupModelGroupsFromLegacy(db))

	require.NoError(t, db.Where(map[string]any{"user_group": "tier0"}).Delete(&UserGroupModelGroup{}).Error)
	require.NoError(t, BackfillUserGroupModelGroupsFromLegacy(db))

	var count int64
	require.NoError(t, db.Model(&UserGroupModelGroup{}).Count(&count).Error)
	require.EqualValues(t, 0, count)
}
