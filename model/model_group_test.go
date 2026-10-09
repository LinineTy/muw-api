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
