// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 专属标签查找：命中返回用户 id，未命中返回 ErrRecordNotFound（调用方据此回 404）。
func TestGetUserIdByApiLabel(t *testing.T) {
	truncateTables(t)

	user := &User{Id: 901, Username: "api-label-owner", AffCode: "aff901", ApiLabel: "abcdefgh"}
	require.NoError(t, DB.Create(user).Error)

	id, err := GetUserIdByApiLabel("abcdefgh")
	require.NoError(t, err)
	assert.Equal(t, 901, id)

	_, err = GetUserIdByApiLabel("zzzzzzzz")
	require.Error(t, err)

	_, err = GetUserIdByApiLabel("")
	require.Error(t, err)
}

// 存量账号补标签：只补「从没分配过」（NULL）的账号，已有标签不动。
// 空串是管理员显式移除前缀留下的，回填不能把它又生成一个随机值。
func TestEnsureUserApiLabels(t *testing.T) {
	truncateTables(t)

	require.NoError(t, DB.Create(&User{Id: 902, Username: "api-label-empty", AffCode: "aff902"}).Error)
	require.NoError(t, DB.Create(&User{Id: 903, Username: "api-label-set", AffCode: "aff903", ApiLabel: "keepkeep"}).Error)
	require.NoError(t, DB.Create(&User{Id: 904, Username: "api-label-cleared", AffCode: "aff904"}).Error)
	// 新加的列在存量库上是 NULL：模拟真正的「还没分配」。
	require.NoError(t, DB.Model(&User{}).Where("id = ?", 902).Update("api_label", gorm.Expr("NULL")).Error)
	require.NoError(t, ensureUserApiLabels(DB))

	var filled User
	require.NoError(t, DB.First(&filled, 902).Error)
	assert.Len(t, filled.ApiLabel, 8)

	var kept User
	require.NoError(t, DB.First(&kept, 903).Error)
	assert.Equal(t, "keepkeep", kept.ApiLabel)

	// 管理员清空（空串）的账号保持为空：清空是显式动作，重启不该把它改回来。
	var cleared User
	require.NoError(t, DB.First(&cleared, 904).Error)
	assert.Equal(t, "", cleared.ApiLabel)

	// 幂等：再跑一次不改变已填标签
	require.NoError(t, ensureUserApiLabels(DB))
	var again User
	require.NoError(t, DB.First(&again, 902).Error)
	assert.Equal(t, filled.ApiLabel, again.ApiLabel)
	assert.Equal(t, 8, len(common.GenerateApiLabel()))
}

// 前缀更新必须按「读到的旧值」做条件更新：并发改同一账号时，后到的一方不能静默覆盖。
func TestUpdateUserApiLabelTx(t *testing.T) {
	truncateTables(t)

	require.NoError(t, DB.Create(&User{Id: 911, Username: "api-label-u1", AffCode: "aff911", ApiLabel: "startlbl"}).Error)
	require.NoError(t, DB.Create(&User{Id: 912, Username: "api-label-u2", AffCode: "aff912", ApiLabel: "takenlbl"}).Error)

	require.NoError(t, UpdateUserApiLabelTx(DB, 911, "newlbl11", "startlbl"))
	var got User
	require.NoError(t, DB.First(&got, 911).Error)
	assert.Equal(t, "newlbl11", got.ApiLabel)

	// 已被别的账号占用：拒绝，且原值不变
	require.Error(t, UpdateUserApiLabelTx(DB, 911, "takenlbl", "newlbl11"))
	require.NoError(t, DB.First(&got, 911).Error)
	assert.Equal(t, "newlbl11", got.ApiLabel)

	// 期望值与库里不一致（别人已经改过）：拒绝
	require.Error(t, UpdateUserApiLabelTx(DB, 911, "otherlbl", "startlbl"))

	// 空串 = 清除前缀
	require.NoError(t, UpdateUserApiLabelTx(DB, 911, "", "newlbl11"))
	require.NoError(t, DB.First(&got, 911).Error)
	assert.Equal(t, "", got.ApiLabel)
}
