// @muw-owned
package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// 对外接口开关：按协议族决定站点是否继续提供某一类 relay 端点。
//
// 与网关（防火墙 / WAF）的分工：「拦不想要的流量」归网关，这里只表达
// 「这个协议今天不对外」。关闭的端点会在鉴权、选路、计费之前直接 403，
// 不写使用日志、不扣费、不进健康度。
//
// 只管对外 relay 路由（/v1、/v1beta，以及插件协议里的 /v1/images/* 与 /v1/responses）；
// 站内 Playground（/pg）与 Midjourney 任务协议（/mj）不在管辖内 —— 前者是站内功能，
// 后者是另一套异步任务协议，按任务与账户计费。
const (
	EndpointChatCompletions   = "chat_completions"
	EndpointResponses         = "responses"
	EndpointAnthropicMessages = "anthropic_messages"
	EndpointGemini            = "gemini"
	EndpointModels            = "models"
	EndpointEmbeddings        = "embeddings"
	EndpointAudio             = "audio"
	EndpointImages            = "images"
	EndpointRerank            = "rerank"
	EndpointMisc              = "misc"
)

// EndpointSetting 的字段全部默认开启：上线这个功能不能让既有站点的对外能力变窄。
type EndpointSetting struct {
	ChatCompletions   bool `json:"chat_completions"`
	Responses         bool `json:"responses"`
	AnthropicMessages bool `json:"anthropic_messages"`
	Gemini            bool `json:"gemini"`
	Models            bool `json:"models"`
	Embeddings        bool `json:"embeddings"`
	Audio             bool `json:"audio"`
	Images            bool `json:"images"`
	Rerank            bool `json:"rerank"`
	Misc              bool `json:"misc"`
}

var endpointSetting = EndpointSetting{
	ChatCompletions:   true,
	Responses:         true,
	AnthropicMessages: true,
	Gemini:            true,
	Models:            true,
	Embeddings:        true,
	Audio:             true,
	Images:            true,
	Rerank:            true,
	Misc:              true,
}

// 403 文案里的中文名；前端展示另有自己的多语言标签（web-next/src/lib/endpoints.ts）。
var endpointDisplayNames = map[string]string{
	EndpointChatCompletions:   "OpenAI Chat Completions",
	EndpointResponses:         "OpenAI Responses",
	EndpointAnthropicMessages: "Anthropic Messages",
	EndpointGemini:            "Gemini",
	EndpointModels:            "模型列表",
	EndpointEmbeddings:        "Embeddings",
	EndpointAudio:             "音频接口",
	EndpointImages:            "图片接口",
	EndpointRerank:            "Rerank",
	EndpointMisc:              "其它接口",
}

func GetEndpointSetting() *EndpointSetting {
	return &endpointSetting
}

func EndpointDisplayName(id string) string {
	if name, ok := endpointDisplayNames[id]; ok {
		return name
	}
	return id
}

// EndpointEnabled 未登记的 id 一律放行：新端点上线时不会被一条陈旧配置误关。
func EndpointEnabled(id string) bool {
	setting := &endpointSetting
	switch id {
	case EndpointChatCompletions:
		return setting.ChatCompletions
	case EndpointResponses:
		return setting.Responses
	case EndpointAnthropicMessages:
		return setting.AnthropicMessages
	case EndpointGemini:
		return setting.Gemini
	case EndpointModels:
		return setting.Models
	case EndpointEmbeddings:
		return setting.Embeddings
	case EndpointAudio:
		return setting.Audio
	case EndpointImages:
		return setting.Images
	case EndpointRerank:
		return setting.Rerank
	case EndpointMisc:
		return setting.Misc
	}
	return true
}

// EndpointSnapshot 供 /api/status 对外公布「本站现在开着哪些接口」。
func EndpointSnapshot() map[string]bool {
	return map[string]bool{
		EndpointChatCompletions:   endpointSetting.ChatCompletions,
		EndpointResponses:         endpointSetting.Responses,
		EndpointAnthropicMessages: endpointSetting.AnthropicMessages,
		EndpointGemini:            endpointSetting.Gemini,
		EndpointModels:            endpointSetting.Models,
		EndpointEmbeddings:        endpointSetting.Embeddings,
		EndpointAudio:             endpointSetting.Audio,
		EndpointImages:            endpointSetting.Images,
		EndpointRerank:            endpointSetting.Rerank,
		EndpointMisc:              endpointSetting.Misc,
	}
}

func init() {
	config.GlobalConfig.Register("endpoint_setting", &endpointSetting)
}
