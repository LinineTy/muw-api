// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 分家后可选组来源 = 该用户组被分配的模型组；没有分配时回退旧逻辑（不清空）。
func TestGetUserUsableGroupsFromModelGroupAssignments(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.ModelGroup{}, &model.UserGroupModelGroup{},
		&model.ChannelModelAssignment{}, &model.ModelGroupModel{},
	))
	prev := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = prev })

	require.NoError(t, db.Create(&model.ModelGroup{Id: 1, Name: "low", DisplayName: "低档", Enabled: true}).Error)
	require.NoError(t, db.Create(&model.ModelGroup{Id: 2, Name: "high", Enabled: true}).Error)
	require.NoError(t, db.Create(&model.ModelGroup{Id: 3, Name: "off", Enabled: false}).Error)
	for _, id := range []int{1, 2, 3} {
		require.NoError(t, db.Create(&model.UserGroupModelGroup{UserGroup: "tier1", ModelGroupId: id}).Error)
	}

	groups := GetUserUsableGroups("tier1")
	require.Contains(t, groups, "low")
	require.Contains(t, groups, "high")
	require.NotContains(t, groups, "off", "停用的模型组不该出现在可选组里")

	// 鉴权口径：新列表 ∪ 已存在的模型组 ∪ 旧列表（存量令牌里的老组名不该立刻 403）
	require.True(t, IsGroupAllowedForUser("tier1", "low"))
	require.True(t, IsGroupAllowedForUser("tier1", ""))
	require.True(t, model.ModelGroupExists("low"))
	require.False(t, model.ModelGroupExists("off"))

	// 没有任何分配的组 → 回退旧逻辑，不能返回空
	require.NotEmpty(t, GetUserUsableGroups("nobody-assigned"))
}
