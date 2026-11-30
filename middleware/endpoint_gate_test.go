// @muw-owned
package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestEndpointGroupForRequest(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodPost, "/v1/chat/completions", operation_setting.EndpointChatCompletions},
		{http.MethodPost, "/v1/completions", operation_setting.EndpointChatCompletions},
		{http.MethodPost, "/v1/responses", operation_setting.EndpointResponses},
		{http.MethodPost, "/v1/responses/", operation_setting.EndpointResponses},
		{http.MethodPost, "/v1/responses/compact", operation_setting.EndpointResponses},
		{http.MethodGet, "/v1/responses/resp_123", operation_setting.EndpointResponses},
		// WebSocket 走 GET，和 POST 归同一组
		{http.MethodGet, "/v1/responses", operation_setting.EndpointResponses},
		{http.MethodPost, "/v1/messages", operation_setting.EndpointAnthropicMessages},
		{http.MethodPost, "/v1beta/models/gemini-2.5-pro:generateContent", operation_setting.EndpointGemini},
		{http.MethodPost, "/v1/models/gemini-2.5-pro:streamGenerateContent", operation_setting.EndpointGemini},
		{http.MethodGet, "/v1beta/models", operation_setting.EndpointModels},
		{http.MethodGet, "/v1beta/openai/models", operation_setting.EndpointModels},
		{http.MethodGet, "/v1/models", operation_setting.EndpointModels},
		{http.MethodGet, "/v1/models/gpt-5", operation_setting.EndpointModels},
		{http.MethodPost, "/v1/embeddings", operation_setting.EndpointEmbeddings},
		{http.MethodPost, "/v1/engines/text-embedding-004/embeddings", operation_setting.EndpointEmbeddings},
		{http.MethodPost, "/v1/audio/speech", operation_setting.EndpointAudio},
		{http.MethodPost, "/v1/audio/transcriptions", operation_setting.EndpointAudio},
		{http.MethodPost, "/v1/images/generations", operation_setting.EndpointImages},
		{http.MethodPost, "/v1/images/edits", operation_setting.EndpointImages},
		// 旧版图像编辑路由，走的是同一套图像转发
		{http.MethodPost, "/v1/edits", operation_setting.EndpointImages},
		{http.MethodPost, "/v1/rerank", operation_setting.EndpointRerank},
		{http.MethodPost, "/v1/moderations", operation_setting.EndpointMisc},
		{http.MethodPost, "/v1/alpha/search", operation_setting.EndpointMisc},
		{http.MethodPost, "/v1/tools/search", operation_setting.EndpointMisc},
		{http.MethodPost, "/v1/videos", operation_setting.EndpointMisc},
		{http.MethodGet, "/v1/videos/task_1", operation_setting.EndpointMisc},
		{http.MethodGet, "/v1/videos/task_1/content", operation_setting.EndpointMisc},
		// 不受管辖：站内 Playground、Midjourney 任务、未实现的路由
		{http.MethodPost, "/pg/chat/completions", ""},
		{http.MethodPost, "/mj/submit/imagine", ""},
		{http.MethodPost, "/1/mj/submit/imagine", ""},
		{http.MethodPost, "/v1/files", ""},
		{http.MethodGet, "/api/status", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, EndpointGroupForRequest(tc.method, tc.path), "%s %s", tc.method, tc.path)
	}
}

// setEndpointOptionForTest 直接改已注册的配置对象，并在用例结束时还原全部字段。
func setEndpointOptionForTest(t *testing.T, values map[string]bool) {
	t.Helper()
	cfg := config.GlobalConfig.Get("endpoint_setting")
	require.NotNil(t, cfg)
	before, err := config.ConfigToMap(cfg)
	require.NoError(t, err)
	update := make(map[string]string, len(values))
	for key, value := range values {
		update[key] = strconv.FormatBool(value)
	}
	require.NoError(t, config.UpdateConfigFromMap(cfg, update))
	t.Cleanup(func() {
		require.NoError(t, config.UpdateConfigFromMap(cfg, before))
	})
}

func TestEndpointGateBlocksDisabledGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setEndpointOptionForTest(t, map[string]bool{
		"anthropic_messages": false,
		"chat_completions":   true,
	})

	r := gin.New()
	r.Use(EndpointGate())
	okHandler := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }
	r.POST("/v1/messages", okHandler)
	r.POST("/v1/chat/completions", okHandler)
	r.POST("/pg/chat/completions", okHandler)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/messages", nil))
	require.Equal(t, http.StatusForbidden, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, EndpointDisabledCode, body["code"])
	require.Equal(t, "anthropic_messages", body["endpoint"])
	errorBody, ok := body["error"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, EndpointDisabledCode, errorBody["code"])
	require.Contains(t, body["message"], "Anthropic Messages")

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil))
	require.Equal(t, http.StatusOK, w.Code)

	// 站内 Playground 不走这套开关：关掉接口不能把站内聊天一起关掉
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/pg/chat/completions", nil))
	require.Equal(t, http.StatusOK, w.Code)
}

func TestEndpointSnapshotCoversKnownGroups(t *testing.T) {
	snapshot := operation_setting.EndpointSnapshot()
	require.Len(t, snapshot, 10)
	for _, id := range []string{
		operation_setting.EndpointChatCompletions,
		operation_setting.EndpointResponses,
		operation_setting.EndpointAnthropicMessages,
		operation_setting.EndpointGemini,
		operation_setting.EndpointModels,
		operation_setting.EndpointEmbeddings,
		operation_setting.EndpointAudio,
		operation_setting.EndpointImages,
		operation_setting.EndpointRerank,
		operation_setting.EndpointMisc,
	} {
		enabled, ok := snapshot[id]
		require.True(t, ok, "missing endpoint %s", id)
		require.True(t, enabled, "endpoint %s should default to enabled", id)
	}
}
