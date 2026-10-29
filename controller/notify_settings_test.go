// @muw-owned
package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetNotifyCatalogListsEveryTypeWithDefaultsAndStats(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousDB := model.DB
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		model.DB = previousDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, database.AutoMigrate(&model.UserNotification{}))
	model.DB = database

	// 历史数据里渠道通知把渠道 ID 拼进了类型，统计要能归到 channel_update 这一类
	require.NoError(t, database.Create(&model.UserNotification{
		UserId: 1, Type: "channel_update_12_3", Title: "legacy", CreatedAt: 1_700_000_000,
	}).Error)
	require.NoError(t, database.Create(&model.UserNotification{
		UserId: 1, Type: dto.NotifyTypeQuotaExceed, Title: "quota", CreatedAt: 1_700_000_100,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("GET", "/api/option/notifications", nil)

	GetNotifyCatalog(ctx)
	require.Equal(t, 200, recorder.Code)

	body := recorder.Body.String()
	for _, needle := range []string{
		`"types"`,
		`"quota_exceed"`,
		`"channel_update"`,
		`"account_status"`,
		`"model_change"`,
		`"health_digest"`,
		`"default_subject"`,
		`"default_body"`,
		`"rate_limit"`,
		`"email_configured"`,
		// 渠道通知的历史动态类型已经并入分类，出现过的次数要能在这一栏看到
		`"total":1`,
	} {
		require.Contains(t, body, needle)
	}
}

func TestUpdateNotifyTemplateRejectsUnknownType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("PUT", "/api/option/notifications",
		strings.NewReader(`{"type":"nope","disabled":false,"subject":"","body":""}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	UpdateNotifyTemplate(ctx)
	require.Contains(t, recorder.Body.String(), `"success":false`)
}
