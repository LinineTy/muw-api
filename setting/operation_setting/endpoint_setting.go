// @muw-owned
package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// 对外 relay 端点开关，按协议族分组。
//
// 管辖 /v1、/v1beta，以及插件协议里的 /v1/images/* 与 /v1/responses；
// /pg（站内 Playground）与 /mj（任务协议）不在管辖内。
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

// EndpointSetting 的字段全部默认开启。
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

// 403 文案里的展示名；前端标签见 web-next/src/lib/endpoints.ts。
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

// EndpointEnabled 对未登记的分组一律放行。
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

// EndpointSnapshot 返回各分组开关的当前值，供 /api/status 下发。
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
