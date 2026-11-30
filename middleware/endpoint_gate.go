// @muw-owned
package middleware

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// EndpointDisabledCode 是关闭接口时返回的错误码，与 /api/status 的 endpoints 字段对应。
const EndpointDisabledCode = "ENDPOINT_DISABLED"

// EndpointGroupForRequest 返回请求所属的开关分组；空串表示不受开关管辖。
//
// 未实现的路由返回空串。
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
	case strings.HasPrefix(p, "/v1/responses"):
		// 建单、压缩、按 id 取回同属 responses
		return operation_setting.EndpointResponses
	case strings.HasPrefix(p, "/v1/videos"):
		// 视频任务没有独立开关，归入其它接口
		return operation_setting.EndpointMisc
	}
	switch p {
	case "/v1/chat/completions", "/v1/completions":
		return operation_setting.EndpointChatCompletions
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

// EndpointGate 在鉴权与计费之前拦下被关闭的分组，返回 403。
//
// 必须挂在 TokenAuth 之前，否则被关掉的端点仍会写一条使用日志。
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
