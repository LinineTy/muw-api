package service

import (
	"errors"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 中继错误的文案要跟着调用方语言走：同一个错误码，中文用户看到中文，
// 英文用户看到英文，日语用户看到日语。上游详情只在「对使用者有意义」的
// 错误码上拼回来，其余错误不把内部细节喷给调用方。
func TestLocalizeRelayError(t *testing.T) {
	require.NoError(t, i18n.Init())

	quota := types.NewError(errors.New("insufficient_user_quota"), types.ErrorCodeInsufficientUserQuota)

	zh, ok := LocalizeRelayError("zh-CN", quota)
	assert.True(t, ok)
	assert.Equal(t, "额度不足，无法完成本次请求", zh)

	en, ok := LocalizeRelayError("en", quota)
	assert.True(t, ok)
	assert.Equal(t, "Insufficient quota for this request", en)

	ja, ok := LocalizeRelayError("ja", quota)
	assert.True(t, ok)
	assert.Equal(t, "残高が不足しているため、このリクエストを実行できません", ja)
}

// 上游给的具体原因对调用方有用：本地化文案 + 原文，且去掉框架加的 status_code 前缀
// （状态码由 HTTP 响应本身表达）。
func TestLocalizeRelayErrorKeepsUpstreamDetail(t *testing.T) {
	require.NoError(t, i18n.Init())

	upstream := types.NewErrorWithStatusCode(
		errors.New("status_code=429, inference exceeds tpm/rpm limit"),
		types.ErrorCodeBadResponseStatusCode,
		429,
	)

	zh, ok := LocalizeRelayError("zh-CN", upstream)
	assert.True(t, ok)
	assert.Equal(t, "上游服务返回错误：inference exceeds tpm/rpm limit", zh)

	en, ok := LocalizeRelayError("en", upstream)
	assert.True(t, ok)
	assert.Equal(t, "The upstream service returned an error: inference exceeds tpm/rpm limit", en)
}

// 内部实现细节（渠道 key 为空、JSON 序列化失败这类）不拼进用户可见文案，
// 但它们仍然要有一句本地化说明，不能整段英文喷出去。
func TestLocalizeRelayErrorHidesInternalDetail(t *testing.T) {
	require.NoError(t, i18n.Init())

	internal := types.NewError(errors.New("channel is nil"), types.ErrorCodeGetChannelFailed)
	zh, ok := LocalizeRelayError("zh-CN", internal)
	assert.True(t, ok)
	assert.Equal(t, "本次请求没有分配到渠道", zh)
	assert.NotContains(t, zh, "channel is nil")
}

// 未知错误码必须原样保留，绝不能因为缺翻译变成空消息。
func TestLocalizeRelayErrorFallsBackToRawMessage(t *testing.T) {
	require.NoError(t, i18n.Init())

	assert.False(t, func() bool { _, ok := LocalizeRelayError("zh-CN", nil); return ok }())

	unknown := types.NewError(errors.New("something odd"), types.ErrorCode("some_unknown_code"))
	_, ok := LocalizeRelayError("zh-CN", unknown)
	assert.False(t, ok)

	noCode := types.NewError(errors.New("plain error"), types.ErrorCode(""))
	_, ok = LocalizeRelayError("zh-CN", noCode)
	assert.False(t, ok)
}

// 错误码 → key 的推导要能处理带冒号、点、连字符的错误码。
func TestRelayErrorKeyNormalizesCode(t *testing.T) {
	assert.Equal(t, "relay_error.channel_no_available_key", RelayErrorKey(types.ErrorCodeChannelNoAvailableKey))
	assert.Equal(t, "relay_error.violation_fee_grok_csam", RelayErrorKey(types.ErrorCodeViolationFeeGrokCSAM))
	assert.Equal(t, "relay_error.insufficient_user_quota", RelayErrorKey(types.ErrorCodeInsufficientUserQuota))
}
