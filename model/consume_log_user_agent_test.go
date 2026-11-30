// @muw-owned
package model

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 调用日志要带上客户端 UA：同一个账号行为不一致时，先看是不是换了客户端。
func TestRecordConsumeLogStoresUserAgent(t *testing.T) {
	previousPath, previousEnabled, previousDB, previousLogDB := common.SQLitePath, common.LogConsumeEnabled, DB, LOG_DB
	common.SQLitePath = filepath.Join(t.TempDir(), "consume-log.db")
	common.LogConsumeEnabled = true
	require.NoError(t, InitDB())
	LOG_DB = DB
	require.NoError(t, DB.AutoMigrate(&User{}, &Log{}))
	t.Cleanup(func() {
		if DB != nil {
			if sqlDB, err := DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		DB = previousDB
		LOG_DB = previousLogDB
		common.SQLitePath = previousPath
		common.LogConsumeEnabled = previousEnabled
	})

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Request.Header.Set("User-Agent", "test-agent/1.0 (smoke)")

	RecordConsumeLog(c, 1, RecordConsumeLogParams{
		ModelName:        "smoke-model",
		Quota:            1000,
		PromptTokens:     10,
		CompletionTokens: 20,
		Other:            NewLogOther(),
	})

	var row Log
	require.NoError(t, DB.Where("model_name = ?", "smoke-model").Last(&row).Error)
	parsed, err := common.StrToMap(row.Other)
	require.NoError(t, err)
	require.Equal(t, "test-agent/1.0 (smoke)", parsed["user_agent"])
}
