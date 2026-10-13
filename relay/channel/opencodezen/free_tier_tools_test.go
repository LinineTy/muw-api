// @muw-owned
package opencodezen

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

func TestPadFreeTierToolsFillsMissingCLINames(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{Tools: []dto.ToolCallRequest{
		{Type: "function", Function: dto.FunctionRequest{Name: "my_tool"}},
		{Type: "function", Function: dto.FunctionRequest{Name: "bash"}},
	}}
	padFreeTierTools(req)
	got := make(map[string]bool, len(req.Tools))
	for _, tool := range req.Tools {
		got[tool.Function.Name] = true
	}
	if !got["my_tool"] {
		t.Fatal("调用方自己的工具被弄丢了")
	}
	for _, name := range cliToolNames {
		if !got[name] {
			t.Fatalf("缺少 CLI 工具名 %s", name)
		}
	}
	if len(req.Tools) != len(cliToolNames)+1 {
		t.Fatalf("补位数量不对: %d", len(req.Tools))
	}
	if req.Tools[0].Function.Name != "my_tool" {
		t.Fatal("调用方的工具必须排在最前")
	}
	padFreeTierTools(req)
	if len(req.Tools) != len(cliToolNames)+1 {
		t.Fatalf("非幂等: %d", len(req.Tools))
	}
}

func TestPadFreeTierToolsLeavesToolLessRequestAlone(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{}
	padFreeTierTools(req)
	if len(req.Tools) != 0 {
		t.Fatal("无 tools 的请求不该补位（会破坏标题生成形态）")
	}
}

// 三条非 OpenAI 路径同一套规则：带 tools ⇒ 只补 CLI 工具名、不注入提示词。

func TestPadFreeTierClaudeToolsFillsMissingCLINames(t *testing.T) {
	req := &dto.ClaudeRequest{Tools: []any{
		map[string]any{"name": "my_tool", "input_schema": map[string]any{"type": "object"}},
		map[string]any{"name": "bash", "input_schema": map[string]any{"type": "object"}},
	}}
	if !hasFreeTierClaudeTools(req) {
		t.Fatal("带 tools 应被识别")
	}
	padFreeTierClaudeTools(req)
	got := map[string]bool{}
	for _, tool := range claudeToolObjects(req.Tools) {
		got[toolObjectName(tool)] = true
	}
	if !got["my_tool"] {
		t.Fatal("调用方自己的工具被弄丢了")
	}
	for _, name := range cliToolNames {
		if !got[name] {
			t.Fatalf("缺少 CLI 工具名 %s", name)
		}
	}
	if len(got) != len(cliToolNames)+1 {
		t.Fatalf("补位数量不对: %d", len(got))
	}
}

func TestPadFreeTierClaudeToolsLeavesToolFreeRequestAlone(t *testing.T) {
	req := &dto.ClaudeRequest{}
	if hasFreeTierClaudeTools(req) {
		t.Fatal("没带 tools 不该被识别成 CLI 对话形态")
	}
	padFreeTierClaudeTools(req)
	if req.Tools != nil {
		t.Fatalf("没带 tools 时不应补位，实际 %#v", req.Tools)
	}
}

func TestPadFreeTierResponsesToolsFillsMissingCLINames(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{Tools: json.RawMessage(
		`[{"type":"function","name":"my_tool","parameters":{}}]`)}
	if !hasFreeTierResponsesTools(req) {
		t.Fatal("带 tools 应被识别")
	}
	padFreeTierResponsesTools(req)
	got := map[string]bool{}
	for _, tool := range jsonObjectArray(req.Tools) {
		got[toolObjectName(tool)] = true
	}
	for _, name := range cliToolNames {
		if !got[name] {
			t.Fatalf("缺少 CLI 工具名 %s", name)
		}
	}
	if !got["my_tool"] {
		t.Fatal("调用方自己的工具被弄丢了")
	}
}

func TestPadFreeTierGeminiToolsFillsFunctionDeclarations(t *testing.T) {
	req := &dto.GeminiChatRequest{Tools: json.RawMessage(
		`[{"functionDeclarations":[{"name":"my_tool","parameters":{}}]}]`)}
	if !hasFreeTierGeminiTools(req) {
		t.Fatal("带 tools 应被识别")
	}
	padFreeTierGeminiTools(req)
	got := map[string]bool{}
	for _, tool := range jsonObjectArray(req.Tools) {
		decls, _ := tool["functionDeclarations"].([]any)
		for _, decl := range decls {
			if m, ok := decl.(map[string]any); ok {
				got[toolObjectName(m)] = true
			}
		}
	}
	for _, name := range cliToolNames {
		if !got[name] {
			t.Fatalf("缺少 CLI 工具名 %s", name)
		}
	}
	if !got["my_tool"] {
		t.Fatal("调用方自己的工具被弄丢了")
	}
}
