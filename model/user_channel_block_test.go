// @muw-owned
package model

import (
	"fmt"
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

// 删用户（软删 / 硬删）都要把规则一起清掉：否则留下孤儿行，而且 id 被复用以后
// 新用户会继承上一位的禁用名单。
func TestDeleteUserRemovesUserChannelBlocks(t *testing.T) {
	openUserChannelBlockTestDB(t)
	// 删用户会连带清一批子表，这里把涉及到的表都建出来（只关心规则表是否被清）。
	require.NoError(t, DB.AutoMigrate(
		&User{},
		&UserSession{},
		&UserAccessToken{},
		&ExternalIdentityClaim{},
		&TwoFA{},
		&TwoFABackupCode{},
		&AuthFlow{},
		&PasskeyCredential{},
		&Token{},
		&UserOAuthBinding{},
	))

	for _, hard := range []bool{false, true} {
		user := &User{
			Username: fmt.Sprintf("blocked-user-%v", hard),
			Password: "x",
			AffCode:  fmt.Sprintf("af%v", hard),
		}
		require.NoError(t, DB.Create(user).Error)
		require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: user.Id, ChannelId: 4001}))
		require.Equal(t, []int{4001}, BlockedChannelIDsForUser(user.Id))

		var err error
		if hard {
			_, err = HardDeleteUserById(user.Id)
		} else {
			_, err = DeleteUserById(user.Id)
		}
		require.NoError(t, err)

		rows, listErr := ListUserChannelBlocks(user.Id)
		require.NoError(t, listErr)
		assert.Empty(t, rows, "用户删掉以后规则不该留在库里（hard=%v）", hard)
		assert.Nil(t, BlockedChannelIDsForUser(user.Id), "缓存也要跟着清（hard=%v）", hard)
	}
}

// 渠道视角的名单要能反查到用户名，删号/删渠道后不报错。
func TestListChannelBlockUsersJoinsUsername(t *testing.T) {
	openUserChannelBlockTestDB(t)
	require.NoError(t, DB.AutoMigrate(&User{}))

	user := &User{Username: "alice", DisplayName: "Alice"}
	require.NoError(t, DB.Create(user).Error)
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: user.Id, ChannelId: 5001}))
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: 9999, ChannelId: 5001}))

	rows, total, err := ListChannelBlockUsers(5001, 0, 100)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, rows, 2)
	assert.Equal(t, user.Id, rows[0].UserId)
	assert.Equal(t, "alice", rows[0].Username)
	assert.Empty(t, rows[1].Username, "用户不存在时留空（前端显示为已删除用户）")

	// 分页：第二页只返回剩下的那条，total 仍是全量。
	page2, total2, err := ListChannelBlockUsers(5001, 1, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total2)
	require.Len(t, page2, 1)
	assert.Empty(t, page2[0].Username)
}

// 决策留痕：只报"本来能选、但被这名用户禁用"的渠道，模型无关的渠道不进日志。
func TestBlockedChannelsForSelectionScopesToCandidates(t *testing.T) {
	openUserChannelBlockTestDB(t)
	// 这条用例验证的是"缓存索引里的候选交集"，必须先打开内存缓存（否则走库兜底）。
	prevMemoryCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = prevMemoryCache })

	blocked := &Channel{Id: 8001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled}
	other := &Channel{Id: 8002, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled}
	channelsIDM = map[int]*Channel{8001: blocked, 8002: other}
	group2model2channels = map[string]map[string][]int{
		"default": {"gpt-4o": {8001}},
	}
	t.Cleanup(func() {
		channelsIDM = map[int]*Channel{}
		group2model2channels = map[string]map[string][]int{}
	})

	got := BlockedChannelsForSelection("default", "gpt-4o", []int{8001, 8002})
	require.Len(t, got, 1, "只报本次候选里被禁掉的那条")
	assert.Equal(t, 8001, got[0].Id)

	assert.Empty(t, BlockedChannelsForSelection("default", "gpt-3.5", []int{8001, 8002}))
	assert.Empty(t, BlockedChannelsForSelection("vip", "gpt-4o", []int{8001}))
	assert.Empty(t, BlockedChannelsForSelection("default", "gpt-4o", nil))
}

// 批量写入走单事务：重复规则跳过，返回真正新增的条数，并按用户刷新索引。
func TestBatchAddUserChannelBlocksSkipsExisting(t *testing.T) {
	openUserChannelBlockTestDB(t)

	const userId = 66
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: userId, ChannelId: 6001}))
	require.NoError(t, AddUserChannelBlock(&UserChannelBlock{UserId: userId, ChannelId: 6002}))

	added, err := BatchAddUserChannelBlocks(userId, []int{6002, 6003, 6004}, "")
	require.NoError(t, err)
	assert.Equal(t, 2, added, "已有规则跳过，只算新增的两条")

	ids := BlockedChannelIDsForUser(userId)
	assert.ElementsMatch(t, []int{6001, 6002, 6003, 6004}, ids, "缓存里是四条")

	// 全部重复时新增 0，且不报错。
	added, err = BatchAddUserChannelBlocks(userId, []int{6001, 6003}, "")
	require.NoError(t, err)
	assert.Equal(t, 0, added)
}

// 不开内存缓存时索引为空，候选交集要能退回数据库算，否则日志标注会静默消失。
func TestBlockedChannelsForSelectionFallsBackToDB(t *testing.T) {
	openUserChannelBlockTestDB(t)
	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}))
	prevMemoryCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() { common.MemoryCacheEnabled = prevMemoryCache })

	require.NoError(t, DB.Create(&Channel{
		Id: 9101, Name: "blocked-in-db", Type: constant.ChannelTypeOpenAI,
		Status: common.ChannelStatusEnabled, Group: "default", Models: "gpt-4o",
	}).Error)
	require.NoError(t, DB.Create(&Channel{
		Id: 9102, Name: "other-model", Type: constant.ChannelTypeOpenAI,
		Status: common.ChannelStatusEnabled, Group: "default", Models: "gpt-3.5-turbo",
	}).Error)
	require.NoError(t, DB.Create(&Ability{Group: "default", Model: "gpt-4o", ChannelId: 9101, Enabled: true}).Error)
	require.NoError(t, DB.Create(&Ability{Group: "default", Model: "gpt-3.5-turbo", ChannelId: 9102, Enabled: true}).Error)

	got := BlockedChannelsForSelection("default", "gpt-4o", []int{9101, 9102})
	require.Len(t, got, 1)
	assert.Equal(t, 9101, got[0].Id)
}
