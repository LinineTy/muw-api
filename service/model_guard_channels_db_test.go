// @muw-owned
package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/model_guard"
	"github.com/stretchr/testify/require"
)

// 渠道规则要真的把渠道停掉，窗口结束再恢复，并且不碰手动停用的渠道。
func TestReconcileModelGuardChannelsDisablesAndRestores(t *testing.T) {
	prevDB, prevLogDB := model.DB, model.LOG_DB
	prevMaster, prevCache, prevRedis, prevSQLite := common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath
	t.Cleanup(func() {
		model.DB, model.LOG_DB = prevDB, prevLogDB
		common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath = prevMaster, prevCache, prevRedis, prevSQLite
		model_guard.SetRulesForTest(nil)
		ResetModelGuardStateForTest()
	})

	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled = false, false, false
	common.SQLitePath = filepath.Join(t.TempDir(), "model-guard-channel.db")
	require.NoError(t, model.InitDB())
	database := model.DB
	sqlDB, err := database.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	model.LOG_DB = database
	require.NoError(t, database.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.ChannelModelSetting{}, &model.ChannelAccount{}))

	target := &model.Channel{Name: "guard-target", Type: 1, Key: "k", Status: common.ChannelStatusEnabled, Models: "m", Group: "default"}
	require.NoError(t, database.Create(target).Error)
	manual := &model.Channel{Name: "manual", Type: 1, Key: "k", Status: common.ChannelStatusManuallyDisabled, Models: "m", Group: "default"}
	require.NoError(t, database.Create(manual).Error)

	rule := model_guard.Rule{
		Id:       "chan",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Channels: []int{target.Id, manual.Id},
		Note:     "夜间停用",
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{0, 1, 2, 3, 4, 5, 6},
			From: "00:00",
			To:   "23:59",
		},
	}
	model_guard.SetRulesForTest([]model_guard.Rule{rule})

	ReconcileModelGuardChannels(context.Background())

	var after model.Channel
	require.NoError(t, database.First(&after, target.Id).Error)
	require.Equal(t, common.ChannelStatusAutoDisabled, after.Status)
	reason := after.GetOtherInfo()["status_reason"]
	require.True(t, strings.HasPrefix(reason.(string), modelGuardChannelReason), "reason=%v", reason)

	var manualAfter model.Channel
	require.NoError(t, database.First(&manualAfter, manual.Id).Error)
	require.Equal(t, common.ChannelStatusManuallyDisabled, manualAfter.Status, "手动停用的渠道不该被自动控制改写")
	require.Empty(t, manualAfter.GetOtherInfo()["status_reason"])

	// 规则撤掉 → 自己停的恢复，手动停的仍然不动
	model_guard.SetRulesForTest(nil)
	ReconcileModelGuardChannels(context.Background())

	var restored model.Channel
	require.NoError(t, database.First(&restored, target.Id).Error)
	require.Equal(t, common.ChannelStatusEnabled, restored.Status)
}

// 没到窗口时间就不该动手（避免对账任务把「暂时不生效」当成「恢复」以外的动作）。
func TestReconcileModelGuardChannelsLeavesChannelAloneOutsideWindow(t *testing.T) {
	prevDB, prevLogDB := model.DB, model.LOG_DB
	prevMaster, prevCache, prevRedis, prevSQLite := common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath
	t.Cleanup(func() {
		model.DB, model.LOG_DB = prevDB, prevLogDB
		common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled, common.SQLitePath = prevMaster, prevCache, prevRedis, prevSQLite
		model_guard.SetRulesForTest(nil)
		ResetModelGuardStateForTest()
	})

	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	common.IsMasterNode, common.MemoryCacheEnabled, common.RedisEnabled = false, false, false
	common.SQLitePath = filepath.Join(t.TempDir(), "model-guard-channel2.db")
	require.NoError(t, model.InitDB())
	database := model.DB
	sqlDB, err := database.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	model.LOG_DB = database
	require.NoError(t, database.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.ChannelModelSetting{}, &model.ChannelAccount{}))

	channel := &model.Channel{Name: "off-window", Type: 1, Key: "k", Status: common.ChannelStatusEnabled, Models: "m", Group: "default"}
	require.NoError(t, database.Create(channel).Error)

	// 只选今天以外的一天：无论此刻星期几，窗口都不会命中
	today := int(time.Now().Weekday())
	model_guard.SetRulesForTest([]model_guard.Rule{{
		Id:       "chan-off",
		Enabled:  true,
		Target:   model_guard.TargetChannel,
		Channels: []int{channel.Id},
		When: model_guard.When{
			Type: model_guard.TypeTime,
			Days: []int{(today + 1) % 7},
			From: "00:00",
			To:   "23:59",
		},
	}})

	ReconcileModelGuardChannels(context.Background())

	var after model.Channel
	require.NoError(t, database.First(&after, channel.Id).Error)
	require.Equal(t, common.ChannelStatusEnabled, after.Status)
}
