// @muw-owned
package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupContextWindowLogDB(t *testing.T) {
	t.Helper()
	prevDB, prevLogDB := model.DB, model.LOG_DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.User{}))
	model.DB = db
	model.LOG_DB = db
	prevRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.RedisEnabled = prevRedis
	})
}

func newContextWindowLogContext() (*gin.Context, *relaycommon.RelayInfo) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`))
	c.Set("token_name", "test-token")
	c.Set("group", "default")
	return c, &relaycommon.RelayInfo{
		UserId:          1,
		TokenId:         1,
		OriginModelName: "DeepSeek-V4.1-Flash",
	}
}

// TestRecordContextWindowErrorLogKeepsRejectedChannel 终局日志要能看出是哪个渠道拒的，
// 不能再落成 channel=0（2026-10-18 排查 7 万输出预算时发现的误导）。
func TestRecordContextWindowErrorLogKeepsRejectedChannel(t *testing.T) {
	setupContextWindowLogDB(t)
	prevSwitch := constant.RecordContextWindowErrorLog
	constant.RecordContextWindowErrorLog = true
	t.Cleanup(func() { constant.RecordContextWindowErrorLog = prevSwitch })

	c, relayInfo := newContextWindowLogContext()
	apiErr := types.NewError(
		errors.New("模型 DeepSeek-V4.1-Flash 上下文超限：输入约 100316 + 输出 70653 = 170969 > 150000"),
		types.ErrorCodeContextWindowExceeded,
		types.ErrOptionWithStatusCode(http.StatusBadRequest),
	)
	recordContextWindowErrorLog(c, relayInfo, apiErr, 91)

	var rec model.Log
	require.NoError(t, model.DB.First(&rec).Error)
	require.Equal(t, model.LogTypeError, rec.Type)
	require.Equal(t, 91, rec.ChannelId)
	require.Contains(t, rec.Other, "context_window_exceeded")
}

// TestRecordNoChannelErrorLogSkipsContextWindowError 同一请求不许落两条 type=5：
// 上下文超限的终局日志统一由 recordContextWindowErrorLog 写。
func TestRecordNoChannelErrorLogSkipsContextWindowError(t *testing.T) {
	setupContextWindowLogDB(t)
	prevSwitch := constant.RecordNoChannelErrorLog
	constant.RecordNoChannelErrorLog = true
	t.Cleanup(func() { constant.RecordNoChannelErrorLog = prevSwitch })

	c, relayInfo := newContextWindowLogContext()
	apiErr := types.NewError(
		errors.New("模型 DeepSeek-V4.1-Flash 上下文超限：输入约 1 + 输出 2 = 3 > 4（已无可用渠道）"),
		types.ErrorCodeContextWindowExceeded,
		types.ErrOptionWithStatusCode(http.StatusBadRequest),
	)
	recordNoChannelErrorLog(c, apiErr, relayInfo)

	var count int64
	require.NoError(t, model.DB.Model(&model.Log{}).Count(&count).Error)
	require.Zero(t, count)
}
