// @muw-owned
package service

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 被用户禁用、因而根本没进候选的渠道，要在决策链路里留一条 skip 事件：
// 否则日志只能看到"选到了别的渠道"，看不出这条渠道是被人为拿掉的。
func TestRecordUserChannelBlockSkipsLeavesPolicyEvent(t *testing.T) {
	originalDB := model.DB
	originalMemoryCacheEnabled := common.MemoryCacheEnabled

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.UserChannelBlock{}, &model.ChannelModelSetting{}, &model.ChannelAccount{}))
	model.DB = db
	common.MemoryCacheEnabled = true

	t.Cleanup(func() {
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		if originalMemoryCacheEnabled && originalDB != nil &&
			originalDB.Migrator().HasTable(&model.Channel{}) && originalDB.Migrator().HasTable(&model.Ability{}) {
			model.InitChannelCache()
		}
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	blockedChannel := &model.Channel{
		Id:     7101,
		Name:   "blocked-for-user",
		Type:   constant.ChannelTypeOpenAI,
		Status: common.ChannelStatusEnabled,
		Group:  "default",
		Models: "gpt-4o",
	}
	otherChannel := &model.Channel{
		Id:     7102,
		Name:   "kept",
		Type:   constant.ChannelTypeOpenAI,
		Status: common.ChannelStatusEnabled,
		Group:  "default",
		Models: "gpt-4o",
	}
	model.SetChannelSelectionIndexForTest(
		map[int]*model.Channel{7101: blockedChannel, 7102: otherChannel},
		map[string]map[string][]int{"default": {"gpt-4o": {7101, 7102}}},
	)
	t.Cleanup(func() {
		model.SetChannelSelectionIndexForTest(nil, nil)
		if originalMemoryCacheEnabled && originalDB != nil &&
			originalDB.Migrator().HasTable(&model.Channel{}) {
			model.InitChannelCache()
		}
	})

	const userId = 42
	require.NoError(t, model.AddUserChannelBlock(&model.UserChannelBlock{UserId: userId, ChannelId: 7101}))
	t.Cleanup(func() {
		_ = model.DeleteUserChannelBlock(userId, 7101)
	})

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("id", userId)

	recordUserChannelBlockSkips(ctx, "default", "gpt-4o")

	events := RequestPolicy(ctx).Events()
	require.Len(t, events, 1, "只报被禁用且在本组候选里的那条")
	assert.Equal(t, 7101, events[0].ChannelID)
	assert.Equal(t, "blocked-for-user", events[0].ChannelName)
	assert.Equal(t, "skip", events[0].Decision.Action)
	assert.Equal(t, "user_channel_block", events[0].Decision.Reason)
	assert.Equal(t, "routing", events[0].Decision.Source)

	// 别的模型 / 别的分组：没有候选交集，不该凭空记一条。
	otherCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	otherCtx.Set("id", userId)
	recordUserChannelBlockSkips(otherCtx, "default", "gpt-3.5-turbo")
	assert.Empty(t, RequestPolicy(otherCtx).Events())

	// 没有规则的用户：什么都不记。
	freeCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	freeCtx.Set("id", userId+1)
	recordUserChannelBlockSkips(freeCtx, "default", "gpt-4o")
	assert.Empty(t, RequestPolicy(freeCtx).Events())
}
