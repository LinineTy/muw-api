// @muw-owned
package opencodezen

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// withPadAllTools 临时切换补位模式：默认只补 read，打开后补全 CLI 的 11 个工具。
func withPadAllTools(t *testing.T, on bool) {
	t.Helper()
	setting := operation_setting.GetOpenCodeZenSetting()
	prev := setting.PadAllTools
	setting.PadAllTools = on
	t.Cleanup(func() { setting.PadAllTools = prev })
}

func openAIToolNames(tools []dto.ToolCallRequest) map[string]bool {
	got := make(map[string]bool, len(tools))
	for _, tool := range tools {
		got[tool.Function.Name] = true
	}
	return got
}

func TestPadFreeTierToolsDefaultsToReadOnly(t *testing.T) {
	withPadAllTools(t, false)
	req := &dto.GeneralOpenAIRequest{Tools: []dto.ToolCallRequest{
		{Type: "function", Function: dto.FunctionRequest{Name: "my_tool"}},
		{Type: "function", Function: dto.FunctionRequest{Name: "bash"}},
	}}
	padFreeTierTools(req)
	got := openAIToolNames(req.Tools)
	if !got["my_tool"] || !got["bash"] {
		t.Fatal("调用方自己的工具被弄丢了")
	}
	if !got["read"] {
		t.Fatal("默认模式必须补上 read（上游判据的最小集）")
	}
	if len(req.Tools) != 3 {
		t.Fatalf("默认模式只该补 read 一个，实际补到 %d 个", len(req.Tools))
	}
	if req.Tools[0].Function.Name != "my_tool" {
		t.Fatal("调用方的工具必须排在最前")
	}
	// 补位工具的 schema 必须非空（上游曾有过只认非空 parameters 的变体）。
	var padded *dto.ToolCallRequest
	for i := range req.Tools {
		if req.Tools[i].Function.Name == "read" {
			padded = &req.Tools[i]
		}
	}
	raw, err := json.Marshal(padded.Function.Parameters)
	if err != nil {
		t.Fatalf("补位工具的参数无法序列化: %v", err)
	}
	if !strings.Contains(string(raw), `"properties":{"input"`) {
		t.Fatalf("补位工具的 schema 应为非空: %s", raw)
	}
	padFreeTierTools(req)
	if len(req.Tools) != 3 {
		t.Fatalf("非幂等: %d", len(req.Tools))
	}
}

func TestPadFreeTierToolsFillsAllCLINamesWhenEnabled(t *testing.T) {
	withPadAllTools(t, true)
	req := &dto.GeneralOpenAIRequest{Tools: []dto.ToolCallRequest{
		{Type: "function", Function: dto.FunctionRequest{Name: "my_tool"}},
		{Type: "function", Function: dto.FunctionRequest{Name: "bash"}},
	}}
	padFreeTierTools(req)
	got := openAIToolNames(req.Tools)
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

// 三条非 OpenAI 路径同一套规则：带 tools ⇒ 只补 padToolNames 里的名字、不注入提示词，
// 且两种模式（默认只 read / 开关打开补全 11 个）都要跟得上。

func TestPadFreeTierClaudeToolsFollowsPadMode(t *testing.T) {
	for _, all := range []bool{false, true} {
		withPadAllTools(t, all)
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
		for _, name := range padToolNames() {
			if !got[name] {
				t.Fatalf("all=%v 缺少工具名 %s", all, name)
			}
		}
		expected := map[string]bool{"my_tool": true, "bash": true}
		for _, name := range padToolNames() {
			expected[name] = true
		}
		if len(got) != len(expected) {
			t.Fatalf("all=%v 补位后工具数不对: %d（期望 %d）", all, len(got), len(expected))
		}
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

func TestPadFreeTierResponsesToolsFollowsPadMode(t *testing.T) {
	for _, all := range []bool{false, true} {
		withPadAllTools(t, all)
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
		for _, name := range padToolNames() {
			if !got[name] {
				t.Fatalf("all=%v 缺少工具名 %s", all, name)
			}
		}
		if !got["my_tool"] {
			t.Fatal("调用方自己的工具被弄丢了")
		}
	}
}

func TestPadFreeTierGeminiToolsFollowsPadMode(t *testing.T) {
	for _, all := range []bool{false, true} {
		withPadAllTools(t, all)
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
		for _, name := range padToolNames() {
			if !got[name] {
				t.Fatalf("all=%v 缺少工具名 %s", all, name)
			}
		}
		if !got["my_tool"] {
			t.Fatal("调用方自己的工具被弄丢了")
		}
	}
}
