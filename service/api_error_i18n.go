// @muw-owned
// 中继错误的本地化渲染。
//
// 背景：错误文案原先由各调用点自己拼，中英文混在一起——同一个用户可能这次收到
// 中文的「输入超出上下文窗口」，下次收到英文的 "no available channel"。这里把
// 「错误码 → 文案」收敛成一层：出口按调用方语言渲染，原始详情（上游给出的具体
// 原因、超限的具体数值）作为补充保留，日志里仍然写完整原文。
package service

import (
	"strings"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// relayErrorDetailCodes 这些错误码的原始信息对使用者有意义（上游的具体原因、
// 超限的具体数值），本地化文案后面补一句原文；其余错误只给本地化文案，
// 原文仍完整写进日志，避免把内部实现细节直接喷给调用方。
var relayErrorDetailCodes = map[types.ErrorCode]bool{
	types.ErrorCodeBadResponseStatusCode:        true,
	types.ErrorCodeBadResponse:                  true,
	types.ErrorCodeBadResponseBody:              true,
	types.ErrorCodeEmptyResponse:                true,
	types.ErrorCodeReadResponseBodyFailed:       true,
	types.ErrorCodeDoRequestFailed:              true,
	types.ErrorCodeCountTokenFailed:             true,
	types.ErrorCodeChannelModelMappedError:      true,
	types.ErrorCodeChannelResponseTimeExceeded:  true,
	types.ErrorCodeChannelInvalidKey:            true,
	types.ErrorCodeChannelParamOverrideInvalid:  true,
	types.ErrorCodeChannelHeaderOverrideInvalid: true,
	types.ErrorCodeChannelAwsClientError:        true,
	types.ErrorCodeAwsInvokeError:               true,
	types.ErrorCodePromptBlocked:                true,
	types.ErrorCodeContextWindowExceeded:        true,
}

// RelayErrorKey 错误码 → i18n key：冒号、点、连字符统一换成下划线。
// 例：channel:no_available_key → relay_error.channel_no_available_key
func RelayErrorKey(code types.ErrorCode) string {
	key := strings.ToLower(string(code))
	key = strings.NewReplacer(":", "_", ".", "_", "-", "_").Replace(key)
	return "relay_error." + key
}

// LocalizeRelayError 把错误渲染成 lang 语言的文案。没有对应翻译时返回 false，
// 调用方保持原文——未知错误码绝不能因为缺翻译而变成空消息。
//
// 原文里由框架加的 "status_code=xxx, " 前缀会去掉：状态码由 HTTP 响应本身表达，
// 塞进文案只会让每种语言都夹一截英文。
func LocalizeRelayError(lang string, e *types.NewAPIError) (string, bool) {
	if e == nil {
		return "", false
	}
	code := e.GetErrorCode()
	if code == "" {
		return "", false
	}
	key := RelayErrorKey(code)
	msg := i18n.Translate(lang, key)
	if msg == "" || msg == key {
		return "", false
	}
	if relayErrorDetailCodes[code] {
		if detail := relayErrorDetail(e); detail != "" && detail != msg {
			msg += relayErrorJoiner(lang) + detail
		}
	}
	return msg, true
}

// relayErrorDetail 取原文里对使用者有意义的细节：去掉框架加的 status_code 前缀，
// 也去掉可能已经存在的重复本地化文案。
func relayErrorDetail(e *types.NewAPIError) string {
	raw := strings.TrimSpace(e.Error())
	if strings.HasPrefix(raw, "status_code=") {
		if idx := strings.Index(raw, ", "); idx >= 0 {
			raw = strings.TrimSpace(raw[idx+2:])
		} else {
			return ""
		}
	}
	return raw
}

// relayErrorJoiner 中文语系用全角冒号，其余用 ASCII 的「: 」。
func relayErrorJoiner(lang string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "zh") {
		return "："
	}
	return ": "
}
