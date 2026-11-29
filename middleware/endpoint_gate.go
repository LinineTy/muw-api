// @muw-owned
package middleware

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// EndpointDisabledCode 关闭接口时回给客户端的机器码，与 /api/status 的 endpoints 字段对应。
const EndpointDisabledCode = "ENDPOINT_DISABLED"

// EndpointGroupForRequest 把一次请求归到「接口开关」的某一组。
//
// 返回空串 = 不受开关管辖（站内 Playground、Midjourney 任务、面板路由、未实现的路由等）。
// 未实现的路由刻意不归类：它们本来就只回 not implemented，开关对它们没有意义。
func EndpointGroupForRequest(method, path string) string {
	p := strings.TrimSuffix(path, "/")
	if p == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(p, "/v1beta/"):
		// /v1beta/models 的 GET 是模型列表，其余（generateContent 等）是 Gemini 生成。
		if method == http.MethodGet {
			return operation_setting.EndpointModels
		}
		return operation_setting.EndpointGemini
	case method == http.MethodPost && strings.HasPrefix(p, "/v1/models/"):
		// POST /v1/models/{model}:{action} 是 Gemini 的路径格式
		return operation_setting.EndpointGemini
	case strings.HasPrefix(p, "/v1/models"):
		return operation_setting.EndpointModels
	}
	switch p {
	case "/v1/chat/completions", "/v1/completions":
		return operation_setting.EndpointChatCompletions
	case "/v1/responses", "/v1/responses/compact":
		return operation_setting.EndpointResponses
	case "/v1/messages":
		return operation_setting.EndpointAnthropicMessages
	case "/v1/embeddings":
		return operation_setting.EndpointEmbeddings
	case "/v1/rerank":
		return operation_setting.EndpointRerank
	case "/v1/moderations", "/v1/alpha/search", "/v1/tools/search", "/v1/tools/fetch", "/v1/realtime":
		return operation_setting.EndpointMisc
	}
	if strings.HasPrefix(p, "/v1/audio/") {
		return operation_setting.EndpointAudio
	}
	if p == "/v1/images/generations" || p == "/v1/images/edits" || p == "/v1/edits" {
		return operation_setting.EndpointImages
	}
	if strings.HasPrefix(p, "/v1/engines/") && strings.HasSuffix(p, "/embeddings") {
		return operation_setting.EndpointEmbeddings
	}
	return ""
}

// EndpointGate 关掉某一组接口后，在鉴权与计费之前直接回 403。
//
// 挂载位置固定在 TokenAuth 之前：不这样的话，被关掉的端点仍会走一次密钥校验与
// 使用日志，用户看到的还是「扣了额度但接口不可用」。
func EndpointGate() gin.HandlerFunc {
	return func(c *gin.Context) {
		group := EndpointGroupForRequest(c.Request.Method, c.Request.URL.Path)
		if group == "" || operation_setting.EndpointEnabled(group) {
			c.Next()
			return
		}
		message := "本站当前未开放该接口（" + operation_setting.EndpointDisplayName(group) + "），如需使用请联系管理员。"
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success":  false,
			"message":  message,
			"code":     EndpointDisabledCode,
			"endpoint": group,
			"error": gin.H{
				"message": message,
				"type":    "invalid_request_error",
				"code":    EndpointDisabledCode,
			},
		})
	}
}
