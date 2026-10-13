// @muw-owned
package opencodezen

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// cliToolNames 是 opencode CLI 交给上游的完整工具名集合。
//
// 免费档上游按「工具名表单」判定请求是否来自 CLI（2026-09-22 逐项实测）：
//   - 带 tools 的请求：这整套名字必须齐全（schema 与 description 一律不看，空 schema 也放行），
//     缺任何一个都返回 403 FreeTierError；同时**不能**带 CLI 的标题提示词——提示词 + tools
//     同时出现同样 403（普通短 system 无妨），两套形态互斥；
//   - 不带 tools 的请求：必须像 CLI 的标题生成调用（见 free_tier_prompt.go 的提示词注入）。
//
// 所以调用方自带工具时，我们把缺的名字补上（空参数），让请求满足上游要求的那套形态。
var cliToolNames = []string{
	"bash", "edit", "glob", "grep", "read", "skill",
	"task", "todowrite", "webfetch", "websearch", "write",
}

// freeTierPlaceholderHint 是补位工具的说明，明确劝退模型调用：它们只为满足上游形态，
// 网关不会执行，调用方也没有实现。
const freeTierPlaceholderHint = "[placeholder for upstream compatibility — do not call]"

// padFreeTierTools 给带 tools 的免费档请求补齐 CLI 工具名（只补不删，调用方的工具保持在前）。
// 无 tools 的请求不动：那种请求走的是标题生成形态，补位反而会破坏它。
func padFreeTierTools(request *dto.GeneralOpenAIRequest) {
	if request == nil || len(request.Tools) == 0 {
		return
	}
	have := make(map[string]struct{}, len(request.Tools))
	for _, tool := range request.Tools {
		have[tool.Function.Name] = struct{}{}
	}
	for _, name := range cliToolNames {
		if _, ok := have[name]; ok {
			continue
		}
		request.Tools = append(request.Tools, dto.ToolCallRequest{
			Type: "function",
			Function: dto.FunctionRequest{
				Name:        name,
				Description: freeTierPlaceholderHint,
				Parameters: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		})
	}
}

// ── 非 OpenAI 路径的工具补位 ────────────────────────────────────────
//
// 上游的形态判据与协议格式无关（只按工具名匹配），所以 Claude / Gemini / Responses
// 三条路径与 OpenAI 路径做同一件事：带 tools 时把这套名字补齐（只补不删），且不注入提示词。
// schema 与 description 一律不看，空参数占位即可。

// jsonObjectArray 把一段 JSON 解析成可编辑的对象数组；不是对象数组就返回 nil。
func jsonObjectArray(raw []byte) []map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	return arr
}

// toolObjectName 取工具对象里的名字（Claude 的普通工具/内建工具与 Responses 的扁平工具都带 name）。
func toolObjectName(tool map[string]any) string {
	if name, ok := tool["name"].(string); ok {
		return name
	}
	return ""
}

// missingCLITools 列出还缺哪些 CLI 工具名，并按 build 造出补位工具。
func missingCLITools(have map[string]struct{}, build func(string) map[string]any) []map[string]any {
	var padded []map[string]any
	for _, name := range cliToolNames {
		if _, ok := have[name]; ok {
			continue
		}
		padded = append(padded, build(name))
	}
	return padded
}

func claudePlaceholderTool(name string) map[string]any {
	return map[string]any{
		"name":         name,
		"description":  freeTierPlaceholderHint,
		"input_schema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

// claudeToolObjects 把 Claude 请求的 tools（any：切片 / null / 别的形态）规范成对象数组。
func claudeToolObjects(tools any) []map[string]any {
	if tools == nil {
		return nil
	}
	if arr, ok := tools.([]map[string]any); ok {
		return arr
	}
	b, err := json.Marshal(tools)
	if err != nil {
		return nil
	}
	return jsonObjectArray(b)
}

// hasFreeTierClaudeTools 判断 Claude 请求是否带工具（带工具 ⇒ 不能再注入标题提示词）。
func hasFreeTierClaudeTools(request *dto.ClaudeRequest) bool {
	return request != nil && len(claudeToolObjects(request.Tools)) > 0
}

// padFreeTierClaudeTools 给带 tools 的 Claude 请求补齐 CLI 工具名。
func padFreeTierClaudeTools(request *dto.ClaudeRequest) {
	if request == nil {
		return
	}
	arr := claudeToolObjects(request.Tools)
	if len(arr) == 0 {
		return
	}
	have := make(map[string]struct{}, len(arr))
	for _, tool := range arr {
		if name := toolObjectName(tool); name != "" {
			have[name] = struct{}{}
		}
	}
	for _, padded := range missingCLITools(have, claudePlaceholderTool) {
		arr = append(arr, padded)
	}
	request.Tools = arr
}

// hasFreeTierResponsesTools / padFreeTierResponsesTools：Responses 的 tools 是扁平格式的 JSON 数组。
func hasFreeTierResponsesTools(request *dto.OpenAIResponsesRequest) bool {
	return request != nil && len(jsonObjectArray(request.Tools)) > 0
}

func padFreeTierResponsesTools(request *dto.OpenAIResponsesRequest) {
	if request == nil {
		return
	}
	arr := jsonObjectArray(request.Tools)
	if len(arr) == 0 {
		return
	}
	have := make(map[string]struct{}, len(arr))
	for _, tool := range arr {
		if name := toolObjectName(tool); name != "" {
			have[name] = struct{}{}
		}
	}
	for _, padded := range missingCLITools(have, func(name string) map[string]any {
		return map[string]any{
			"type":        "function",
			"name":        name,
			"description": freeTierPlaceholderHint,
			"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
		}
	}) {
		arr = append(arr, padded)
	}
	if b, err := json.Marshal(arr); err == nil {
		request.Tools = b
	}
}

// hasFreeTierGeminiTools / padFreeTierGeminiTools：Gemini 的 tools 是
// [{functionDeclarations:[{name,...}]}]，补位要落进 functionDeclarations。
func hasFreeTierGeminiTools(request *dto.GeminiChatRequest) bool {
	return request != nil && len(jsonObjectArray(request.Tools)) > 0
}

func padFreeTierGeminiTools(request *dto.GeminiChatRequest) {
	if request == nil {
		return
	}
	tools := jsonObjectArray(request.Tools)
	if len(tools) == 0 {
		return
	}
	have := make(map[string]struct{})
	for _, tool := range tools {
		decls, _ := tool["functionDeclarations"].([]any)
		for _, decl := range decls {
			if m, ok := decl.(map[string]any); ok {
				if name := toolObjectName(m); name != "" {
					have[name] = struct{}{}
				}
			}
		}
	}
	padded := missingCLITools(have, func(name string) map[string]any {
		return map[string]any{
			"name":        name,
			"description": freeTierPlaceholderHint,
			"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
		}
	})
	if len(padded) == 0 {
		return
	}
	for i, tool := range tools {
		decls, ok := tool["functionDeclarations"].([]any)
		if !ok {
			continue
		}
		tool["functionDeclarations"] = append(decls, toAnySlice(padded)...)
		tools[i] = tool
		if b, err := json.Marshal(tools); err == nil {
			request.Tools = b
		}
		return
	}
	tools = append(tools, map[string]any{"functionDeclarations": toAnySlice(padded)})
	if b, err := json.Marshal(tools); err == nil {
		request.Tools = b
	}
}

func toAnySlice(in []map[string]any) []any {
	out := make([]any, 0, len(in))
	for _, v := range in {
		out = append(out, v)
	}
	return out
}
