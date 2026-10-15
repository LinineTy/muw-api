// @muw-owned
package opencodezen

import (
	"encoding/json"
	"strings"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// 适配器接线：免费档请求经 Convert*Request 之后，真正会发出去的 JSON 必须**只**满足两套形态之一 ——
// 带 tools ⇒ 补上 padToolNames 里的工具名且不含标题提示词；不带 tools ⇒ 含标题提示词。混着塞上游会 403。

func freeTierInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ApiKey: ""},
		IsStream:    true,
	}
}

func bodyOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	return string(b)
}

// assertCLIShape 断言"CLI 对话形态"：补位工具名（默认只 read）已补上，且不含标题提示词。
func assertCLIShape(t *testing.T, body string) {
	t.Helper()
	for _, name := range padToolNames() {
		if !strings.Contains(body, `"`+name+`"`) {
			t.Fatalf("出站体缺少 CLI 工具名 %s：%s", name, body[:min(len(body), 400)])
		}
	}
	if strings.Contains(body, "You are a title generator") {
		t.Fatalf("带 tools 的请求不该带标题提示词：%s", body[:min(len(body), 400)])
	}
}

func TestClaudeConvertPadsToolsInsteadOfPrompting(t *testing.T) {
	a := &Adaptor{}
	req := &dto.ClaudeRequest{
		Model:  "big-pickle",
		System: "be nice",
		Tools:  []any{map[string]any{"name": "my_tool", "input_schema": map[string]any{"type": "object"}}},
	}
	converted, err := a.ConvertClaudeRequest(nil, freeTierInfo(), req)
	if err != nil {
		t.Fatalf("ConvertClaudeRequest: %v", err)
	}
	body := bodyOf(t, converted)
	assertCLIShape(t, body)
	if !strings.Contains(body, "my_tool") {
		t.Fatal("调用方自己的工具被弄丢了")
	}
}

func TestClaudeConvertPromptsWhenToolFree(t *testing.T) {
	a := &Adaptor{}
	converted, err := a.ConvertClaudeRequest(nil, freeTierInfo(), &dto.ClaudeRequest{Model: "big-pickle", Messages: nil})
	if err != nil {
		t.Fatalf("ConvertClaudeRequest: %v", err)
	}
	if body := bodyOf(t, converted); !strings.Contains(body, "You are a title generator") {
		t.Fatalf("无 tools 的 Claude 请求应带标题提示词：%s", body[:min(len(body), 300)])
	}
}

func TestGeminiConvertPadsToolsInsteadOfPrompting(t *testing.T) {
	a := &Adaptor{}
	req := &dto.GeminiChatRequest{
		Tools: json.RawMessage(`[{"functionDeclarations":[{"name":"my_tool","parameters":{"type":"object"}}]}]`),
	}
	converted, err := a.ConvertGeminiRequest(nil, freeTierInfo(), req)
	if err != nil {
		t.Fatalf("ConvertGeminiRequest: %v", err)
	}
	body := bodyOf(t, converted)
	assertCLIShape(t, body)
	if !strings.Contains(body, "my_tool") {
		t.Fatal("调用方自己的工具被弄丢了")
	}
}

func TestResponsesConvertPadsToolsInsteadOfPrompting(t *testing.T) {
	a := &Adaptor{}
	req := dto.OpenAIResponsesRequest{Tools: json.RawMessage(`[{"type":"function","name":"my_tool","parameters":{}}]`)}
	converted, err := a.ConvertOpenAIResponsesRequest(nil, freeTierInfo(), req)
	if err != nil {
		t.Fatalf("ConvertOpenAIResponsesRequest: %v", err)
	}
	body := bodyOf(t, converted)
	assertCLIShape(t, body)
	if !strings.Contains(body, "my_tool") {
		t.Fatal("调用方自己的工具被弄丢了")
	}
}

// OpenAI 路径的行为不能被这次改动带偏（回归网）。
func TestOpenAIConvertKeepsTwoShapes(t *testing.T) {
	a := &Adaptor{}
	withTools, err := a.ConvertOpenAIRequest(nil, freeTierInfo(), &dto.GeneralOpenAIRequest{
		Tools: []dto.ToolCallRequest{{Type: "function", Function: dto.FunctionRequest{Name: "my_tool"}}},
	})
	if err != nil {
		t.Fatalf("ConvertOpenAIRequest: %v", err)
	}
	assertCLIShape(t, bodyOf(t, withTools))

	noTools, err := a.ConvertOpenAIRequest(nil, freeTierInfo(), &dto.GeneralOpenAIRequest{})
	if err != nil {
		t.Fatalf("ConvertOpenAIRequest: %v", err)
	}
	if body := bodyOf(t, noTools); !strings.Contains(body, "You are a title generator") {
		t.Fatal("无 tools 的 OpenAI 请求应带标题提示词")
	}
}
