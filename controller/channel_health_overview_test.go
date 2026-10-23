package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 模型级性能概览对普通用户同样下发延迟 / 首字 / 吞吐：这里遮蔽的只是「哪条渠道」，
// 不是「这个模型快不快」（与上游 /api/perf-metrics 对所有人开放的口径一致）。
func TestGetModelHealthOverviewKeepsLatencyForEveryRole(t *testing.T) {
	database := modelManagementDB(t, "sqlite", "")
	require.NoError(t, database.AutoMigrate(&model.ChannelTestRecord{}))

	const modelName = "overview-probe-model"
	now := time.Now().Unix()
	for i := 0; i < 20; i++ {
		ttft := 300
		tokens := 100
		require.NoError(t, database.Create(&model.ChannelTestRecord{
			ChannelId:    1,
			ChannelName:  "probe-channel",
			ModelName:    modelName,
			Success:      true,
			ResponseTime: 1200,
			Source:       model.ChannelTestSourceTest,
			TtftMs:       &ttft,
			OutputTokens: &tokens,
			CreatedAt:    now - int64(i*10),
		}).Error)
	}

	call := func(role int) map[string]any {
		t.Helper()
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		context.Request = httptest.NewRequest(
			http.MethodGet, "/api/channel/health/overview?model="+modelName+"&days=1", nil)
		context.Set("role", role)
		context.Set("id", 1)
		GetModelHealthOverview(context)
		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()
		require.NotContains(t, body, "latency_hidden")

		var payload struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &payload))
		return payload.Data
	}

	for _, role := range []int{common.RoleCommonUser, common.RoleAdminUser} {
		data := call(role)
		assert.Greater(t, data["latency_p50"].(float64), 0.0, "role %d 应拿到延迟中位数", role)
		assert.Greater(t, data["latency_p95"].(float64), 0.0, "role %d 应拿到 p95", role)
		assert.Equal(t, 300.0, data["ttft_p50"].(float64), "role %d 应拿到首字中位数", role)
		assert.Greater(t, data["tps"].(float64), 0.0, "role %d 应拿到吞吐", role)

		// 窗口开头是空桶（没人用），找一个有请求的桶核对走势里的延迟与吞吐。
		series, ok := data["series"].([]any)
		require.True(t, ok)
		require.NotEmpty(t, series)
		var used map[string]any
		for _, point := range series {
			bucket := point.(map[string]any)
			if bucket["request_count"].(float64) > 0 {
				used = bucket
				break
			}
		}
		require.NotNil(t, used, "role %d 应至少有一个非空桶", role)
		assert.Greater(t, used["latency_p50"].(float64), 0.0,
			"role %d 的走势桶里应保留延迟", role)
		assert.Greater(t, used["tps"].(float64), 0.0,
			"role %d 的走势桶里应保留吞吐", role)
	}
}
