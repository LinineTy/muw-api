// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openUserChannelBlockTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&UserChannelBlock{}))
	prev := DB
	DB = db
	t.Cleanup(func() {
		DB = prev
		_ = RefreshUserChannelBlockCache()
	})
	require.NoError(t, RefreshUserChannelBlockCache())
}

// 规则写进去以后，选路过滤能把这条渠道整条剔掉；同一 (用户, 渠道) 不允许重复写。
func TestUserChannelBlockFiltersChannelOut(t *testing.T) {
	openUserChannelBlockTestDB(t)

	const userId = 7
	const blockedChannel = 1002
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: userId, ChannelId: blockedChannel}))
	assert.Equal(t, []int{blockedChannel}, BlockedChannelIDsForUser(userId), "缓存要跟着写操作刷新")
	assert.Nil(t, BlockedChannelIDsForUser(userId+1), "别的用户不受影响")

	err := AddUserChannelBlock(&UserChannelBlock{UserId: userId, ChannelId: blockedChannel})
	assert.ErrorIs(t, err, ErrUserChannelBlockExists)

	blocked := &Channel{Id: blockedChannel, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled}
	allowed := &Channel{Id: 1001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled}
	filters := []dto.ChannelFilter{{
		Kind:              dto.FilterUserChannelBlock,
		BlockedChannelIds: BlockedChannelIDsForUser(userId),
	}}
	ok, kind := ChannelSatisfiesFilters(blocked, "gpt-4o", filters)
	assert.False(t, ok)
	assert.Equal(t, dto.FilterUserChannelBlock, kind)
	ok, _ = ChannelSatisfiesFilters(allowed, "gpt-4o", filters)
	assert.True(t, ok)

	// 渠道列表过滤（缓存路径）跑同一个谓词。
	channelsIDM = map[int]*Channel{1001: allowed, blockedChannel: blocked}
	t.Cleanup(func() { channelsIDM = map[int]*Channel{} })
	kept, emptiedBy := filterCandidateIDs([]int{1001, blockedChannel}, "gpt-4o", filters)
	assert.Equal(t, []int{1001}, kept)
	assert.Empty(t, emptiedBy)

	// 放回去以后重新可见。
	require.NoError(t, DeleteUserChannelBlock(userId, blockedChannel))
	assert.Nil(t, BlockedChannelIDsForUser(userId))
	ok, _ = ChannelSatisfiesFilters(blocked, "gpt-4o", []dto.ChannelFilter{{
		Kind:              dto.FilterUserChannelBlock,
		BlockedChannelIds: BlockedChannelIDsForUser(userId),
	}})
	assert.True(t, ok, "解禁之后这条渠道重新参与选路")
}

// 渠道被删时，指向它的规则一起清掉，不让孤儿行留在库里。
func TestDeleteChannelRemovesUserChannelBlocks(t *testing.T) {
	openUserChannelBlockTestDB(t)
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: 1, ChannelId: 3001}))
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: 2, ChannelId: 3001}))

	tx := DB.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, deleteUserChannelBlocksForChannels(tx, []int{3001}))
	require.NoError(t, tx.Commit().Error)

	rows, err := ListUserChannelBlocks(1)
	require.NoError(t, err)
	assert.Empty(t, rows)
}
