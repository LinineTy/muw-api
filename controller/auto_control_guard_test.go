// @muw-owned
package controller

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 自动控制不允许覆盖手动禁用：账户/渠道被人为停用后，套餐耗尽之类的自动判定
// 只能保持原状态，否则状态会被改写成自动禁用、随后被自动恢复悄悄启用。
func TestAutoControlNeverOverridesManualDisable(t *testing.T) {
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	previousMaster, previousCache, previousRedis, previousSQLite := common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousType, previousLogType)
		common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath = previousMaster, previousCache, previousRedis, previousSQLite
	})
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled = false, false, false
	common.SQLitePath = filepath.Join(t.TempDir(), "auto-control-guard.db")
	require.NoError(t, model.InitDB())
	database := model.DB
	sqlDB, err := database.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	model.LOG_DB = database
	common.SetLogDatabaseType(common.MainDatabaseType())
	require.NoError(t, database.AutoMigrate(
		&model.Account{}, &model.Channel{}, &model.ChannelAccount{},
		&model.User{}, &model.UserNotification{}, &model.Ability{},
	))

	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 100
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	// 只开站内通道：测试环境没有 SMTP，带上 email 会让整体投递返回错误。
	admin := &model.User{
		Username: "auto-control-admin",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Setting:  `{"notify_types":["web"]}`,
	}
	require.NoError(t, database.Create(admin).Error)

	// 场景一：账户与渠道都是手动禁用 —— 自动控制必须一个字节都不动。
	manualAccount := &model.Account{Name: "manual-account", Status: common.ChannelStatusManuallyDisabled}
	require.NoError(t, database.Create(manualAccount).Error)
	manualChannel := &model.Channel{Name: "manual-channel", Status: common.ChannelStatusManuallyDisabled, AccountId: manualAccount.Id}
	require.NoError(t, database.Create(manualChannel).Error)
	require.NoError(t, database.Create(&model.ChannelAccount{ChannelId: manualChannel.Id, AccountId: manualAccount.Id, Enabled: true}).Error)

	changed := service.DisableAccountWithChannels(context.Background(), manualAccount,
		[]*model.Channel{manualChannel}, service.CodingPlanExhaustedReason)
	assert.False(t, changed, "auto control must not report a change on a manually disabled account")

	var reloadedAccount model.Account
	require.NoError(t, database.First(&reloadedAccount, manualAccount.Id).Error)
	assert.Equal(t, common.ChannelStatusManuallyDisabled, reloadedAccount.Status)
	assert.NotContains(t, reloadedAccount.OtherInfo, service.CodingPlanExhaustedReason)

	var reloadedChannel model.Channel
	require.NoError(t, database.First(&reloadedChannel, manualChannel.Id).Error)
	assert.Equal(t, common.ChannelStatusManuallyDisabled, reloadedChannel.Status, "manual channel must stay manually disabled")
	assert.NotContains(t, reloadedChannel.OtherInfo, service.CodingPlanExhaustedReason)

	var notifications int64
	require.NoError(t, database.Model(&model.UserNotification{}).Count(&notifications).Error)
	assert.Zero(t, notifications, "no status change, no notification")

	// 场景二：账户可用、渠道可用 —— 正常停用，并给管理员落一条站内消息。
	liveAccount := &model.Account{Name: "live-account", Status: common.ChannelStatusEnabled}
	require.NoError(t, database.Create(liveAccount).Error)
	liveChannel := &model.Channel{Name: "live-channel", Status: common.ChannelStatusEnabled, AccountId: liveAccount.Id}
	require.NoError(t, database.Create(liveChannel).Error)
	require.NoError(t, database.Create(&model.ChannelAccount{ChannelId: liveChannel.Id, AccountId: liveAccount.Id, Enabled: true}).Error)

	changed = service.DisableAccountWithChannels(context.Background(), liveAccount,
		[]*model.Channel{liveChannel}, service.CodingPlanExhaustedReason)
	assert.True(t, changed)

	var liveReloaded model.Account
	require.NoError(t, database.First(&liveReloaded, liveAccount.Id).Error)
	assert.Equal(t, common.ChannelStatusAutoDisabled, liveReloaded.Status)
	assert.Contains(t, liveReloaded.OtherInfo, service.CodingPlanExhaustedReason)

	var liveChannelReloaded model.Channel
	require.NoError(t, database.First(&liveChannelReloaded, liveChannel.Id).Error)
	assert.Equal(t, common.ChannelStatusAutoDisabled, liveChannelReloaded.Status)

	var notifyCount int64
	require.NoError(t, database.Model(&model.UserNotification{}).
		Where("user_id = ? AND type = ?", admin.Id, "account_status").Count(&notifyCount).Error)
	assert.EqualValues(t, 1, notifyCount, "admin gets one in-app notification when the account is disabled")

	// 场景三：手动禁用的渠道不参与联动（账户可用时只停账户）。
	mixedAccount := &model.Account{Name: "mixed-account", Status: common.ChannelStatusEnabled}
	require.NoError(t, database.Create(mixedAccount).Error)
	mixedChannel := &model.Channel{Name: "mixed-channel", Status: common.ChannelStatusManuallyDisabled, AccountId: mixedAccount.Id}
	require.NoError(t, database.Create(mixedChannel).Error)
	require.NoError(t, database.Create(&model.ChannelAccount{ChannelId: mixedChannel.Id, AccountId: mixedAccount.Id, Enabled: true}).Error)

	changed = service.DisableAccountWithChannels(context.Background(), mixedAccount,
		[]*model.Channel{mixedChannel}, service.CodingPlanExhaustedReason)
	assert.False(t, changed, "only a manually disabled channel is linked; nothing to change")

	var mixedChannelReloaded model.Channel
	require.NoError(t, database.First(&mixedChannelReloaded, mixedChannel.Id).Error)
	assert.Equal(t, common.ChannelStatusManuallyDisabled, mixedChannelReloaded.Status)
}
