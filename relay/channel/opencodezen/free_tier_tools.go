// @muw-owned
package opencodezen

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// cliToolNames 是 opencode CLI 交给上游的完整工具名集合（自 opencode 1.18.32 实抓）。
//
// 免费档上游按「工具名」判定带 tools 的请求是不是 CLI 发来的，判据收窄过两次：
//   - 2026-09-22：整套名字必须齐全（schema 与 description 不看）；
//   - 2026-10-15：实测出最小集只是**小写 read 一个名字** —— 官方 11 个名字逐个单带，
//     只有 read 放行，其余（bash / edit / grep / write / glob / task / webfetch /
//     websearch / skill、大写的 Read）单带一律 403 FreeTierError；带 read 之后额外工具
//     不限量（官方 11 个 + 100 个本地工具也放行）。同一天上游还短暂跑过一个"要求工具
//     参数 schema 非空"的变体，几分钟后消失。
//
// 所以默认只补 minimalPadToolNames（read），把会被模型看见的占位工具压到最少；
// 上游再收紧时把 opencode_zen_setting.pad_all_tools 打开即可改回补全 11 个，用来分辨
// "上游又加严"还是"上游换了判据"。
//
// 不带 tools 的请求走另一套形态：必须像 CLI 的标题生成调用（见 free_tier_prompt.go）。
// 两套形态互斥：标题提示词 + tools 同时出现一样 403。
var cliToolNames = []string{
	"bash", "edit", "glob", "grep", "read", "skill",
	"task", "todowrite", "webfetch", "websearch", "write",
}

// minimalPadToolNames 是默认补位集：上游当前只认 read 这一个名字。
var minimalPadToolNames = []string{"read"}

// freeTierPlaceholderHint 是补位工具的说明，明确劝退模型调用：它们只为满足上游形态，
// 网关不会执行，调用方也没有实现。
const freeTierPlaceholderHint = "[placeholder for upstream compatibility — do not call]"

// padToolNames 返回本轮要补的工具名：默认只有 read；开关打开时是 CLI 全部 11 个。
func padToolNames() []string {
	if operation_setting.GetOpenCodeZenSetting().PadAllTools {
		return cliToolNames
	}
	return minimalPadToolNames
}

// freeTierPlaceholderSchema 是补位工具的 parameters：非空（历史上有过一个只认非空
// schema 的上游变体），内容最小化以免诱导模型调用。
func freeTierPlaceholderSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"input": map[string]any{"type": "string", "description": freeTierPlaceholderHint},
		},
	}
}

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
	for _, name := range padToolNames() {
		if _, ok := have[name]; ok {
			continue
		}
		schemaBytes, err := json.Marshal(freeTierPlaceholderSchema())
		if err != nil {
			continue
		}
		request.Tools = append(request.Tools, dto.ToolCallRequest{
			Type: "function",
			Function: dto.FunctionRequest{
				Name:        name,
				Description: freeTierPlaceholderHint,
				Parameters:  schemaBytes,
			},
		})
	}
}

// ── 非 OpenAI 路径的工具补位 ────────────────────────────────────────
//
// 上游的形态判据与协议格式无关（只按工具名匹配），所以 Claude / Gemini / Responses
// 三条路径与 OpenAI 路径做同一件事：带 tools 时按 padToolNames 补齐（只补不删），
// 且不注入提示词。补位工具的 schema 用最小非空形态。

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

// missingCLITools 列出还缺哪些工具名（见 padToolNames），并按 build 造出补位工具。
func missingCLITools(have map[string]struct{}, build func(string) map[string]any) []map[string]any {
	var padded []map[string]any
	for _, name := range padToolNames() {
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
		"input_schema": freeTierPlaceholderSchema(),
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
			"parameters":  freeTierPlaceholderSchema(),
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
			"parameters":  freeTierPlaceholderSchema(),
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
