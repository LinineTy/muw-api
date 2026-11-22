// @muw-owned
package service

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newNotifyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	prevDB := model.DB
	t.Cleanup(func() { model.DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserNotification{}))
	return db
}

func seedNotifyUser(t *testing.T, db *gorm.DB, id int, name string, activated int, email string, setting string) {
	t.Helper()
	user := model.User{
		Id:        id,
		Username:  name,
		AffCode:   "aff-" + name,
		Status:    common.UserStatusEnabled,
		Activated: activated,
		Email:     email,
		Setting:   setting,
	}
	require.NoError(t, db.Create(&user).Error)
	if activated != 1 {
		// activated 列带 default:1，插 0 会被 GORM 省略并按默认值写 1，必须显式回写。
		require.NoError(t, db.Model(&model.User{}).Where("id = ?", id).Update("activated", activated).Error)
	}
}

// 按用户视图：激活筛选、通道筛选、配置状态筛选与汇总口径。
func TestNotificationAccountsFilters(t *testing.T) {
	db := newNotifyTestDB(t)
	seedNotifyUser(t, db, 1, "ready-mail", 1, "a@example.com", "")
	seedNotifyUser(t, db, 2, "no-mail", 1, "", "")
	seedNotifyUser(t, db, 3, "pending", 0, "p@example.com", "")

	_, rows, summary := NotificationAccounts(NotifyAccountsQuery{Activated: "1"})
	assert.Len(t, rows, 2)
	assert.Equal(t, 3, summary.Total, "汇总不随激活筛选变化")
	assert.Equal(t, 2, summary.Activated)
	assert.Equal(t, 1, summary.Unactivated)
	assert.Equal(t, 2, summary.EmailReady)
	assert.Equal(t, 1, summary.EmailMissing)

	total, rows, _ := NotificationAccounts(NotifyAccountsQuery{Activated: "1", Channel: "email", Configured: "no"})
	assert.Equal(t, 1, total)
	require.Len(t, rows, 1)
	assert.Equal(t, 2, rows[0].Id)

	total, _, _ = NotificationAccounts(NotifyAccountsQuery{Activated: "all", Keyword: "PENDING"})
	assert.Equal(t, 1, total, "关键词大小写不敏感且能命中未激活用户")

	// 只选通道、不选配置状态时，按该通道已配置过滤（不能是空操作）。
	total, rows, _ = NotificationAccounts(NotifyAccountsQuery{Activated: "all", Channel: "email"})
	assert.Equal(t, 2, total)
	require.Len(t, rows, 2)
	assert.Equal(t, 1, rows[0].Id)
	assert.Equal(t, 3, rows[1].Id)
}

// 自定义投递：默认不含未激活、尊重用户通道设置；强制开关可覆盖。
func TestDeliverAdminNoticeRespectsActivationAndPreferences(t *testing.T) {
	db := newNotifyTestDB(t)
	seedNotifyUser(t, db, 1, "on", 1, "", `{"notify_types":["web"]}`)
	seedNotifyUser(t, db, 2, "off", 1, "", `{"notify_types":["web"]}`)

	result, err := DeliverAdminNotice(AdminNoticeRequest{
		UserIds:  []int{1, 2},
		Title:    "维护通知",
		Body:     "今晚 23:00 起维护",
		Channels: []string{"web", "email"},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, result.Delivered)
	assert.Equal(t, 2, result.Web)
	assert.Equal(t, 0, result.Email, "没配地址就不发邮件，也不算失败")

	// 未激活用户默认跳过；显式包含才会投递。
	pending := model.User{Id: 3, Username: "pending", AffCode: "aff-pending", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&pending).Error)
	// activated 列带 default:1，插 0 会被 GORM 省略并按默认值写 1，必须显式回写。
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 3).Update("activated", 0).Error)
	result, err = DeliverAdminNotice(AdminNoticeRequest{
		UserIds: []int{3}, Title: "t", Body: "b", Channels: []string{"web"},
	})
	require.NoError(t, err)
	assert.Equal(t, 0, result.Delivered)
	assert.Equal(t, 1, result.SkippedTotal)
	require.Len(t, result.Skipped, 1)
	assert.Equal(t, "unactivated", result.Skipped[0].Reason)

	result, err = DeliverAdminNotice(AdminNoticeRequest{
		UserIds: []int{3}, Title: "t", Body: "b", Channels: []string{"web"}, IncludeUnactivated: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, result.Delivered)
}

// 站内消息落库失败时要记成 web_failed，不能回落成「用户关了这条通道」。
func TestDeliverAdminNoticeReportsWebFailure(t *testing.T) {
	db := newNotifyTestDB(t)
	seedNotifyUser(t, db, 1, "broken", 1, "", `{"notify_types":["web"]}`)
	require.NoError(t, db.Migrator().DropTable(&model.UserNotification{}))

	result, err := DeliverAdminNotice(AdminNoticeRequest{
		UserIds:  []int{1},
		Title:    "t",
		Body:     "b",
		Channels: []string{dto.NotifyTypeWeb},
	})
	require.NoError(t, err)
	assert.Equal(t, 0, result.Delivered)
	assert.Equal(t, 1, result.WebFailed)
	require.Len(t, result.Skipped, 1)
	assert.Equal(t, "web_failed", result.Skipped[0].Reason)
}

func TestDeliverAdminNoticeValidation(t *testing.T) {
	newNotifyTestDB(t)

	_, err := DeliverAdminNotice(AdminNoticeRequest{UserIds: []int{1}, Title: "", Body: "b", Channels: []string{"web"}})
	assert.Error(t, err)

	_, err = DeliverAdminNotice(AdminNoticeRequest{UserIds: []int{1}, Title: "t", Body: "b", Channels: nil})
	assert.Error(t, err, "通道不能为空")

	ids := make([]int, AdminNoticeMaxRecipients+1)
	for i := range ids {
		ids[i] = i + 1
	}
	_, err = DeliverAdminNotice(AdminNoticeRequest{UserIds: ids, Title: "t", Body: "b", Channels: []string{"web"}})
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "100"), err.Error())
}
