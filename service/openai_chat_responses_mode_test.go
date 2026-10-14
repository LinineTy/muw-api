package service

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/stretchr/testify/assert"
)

// 渠道级开关（chat_via_responses）压过全局改道策略：它表达的是"这个上游说 Responses"。
func TestShouldChatCompletionsUseResponses(t *testing.T) {
	// 开：不依赖任何全局策略
	assert.True(t, ShouldChatCompletionsUseResponses(true, 0, 0, "any-model"))
	assert.True(t, ShouldChatCompletionsUseResponses(true, 42, 61, "sensenova-6.8-flash-lite"))

	// 关：跟随全局策略（默认策略是关的）
	assert.False(t, ShouldChatCompletionsUseResponses(false, 0, 0, "any-model"))

	// 关但全局策略按渠道类型命中：仍然改道
	// ⚠️ 全局策略要同时命中渠道与模型正则：ModelPatterns 为空 = 永不命中
	policy := model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:       true,
		ChannelTypes:  []int{61},
		ModelPatterns: []string{"^sensenova-"},
	}
	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 0, 61, "sensenova-6.8-flash-lite"))
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 0, 1, "gpt-4o"))
}
