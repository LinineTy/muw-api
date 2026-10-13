// @muw-owned
package controller

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// 选不到渠道时，消息里必须带上真正的原因；没有上一次失败时保持原样。
func TestAppendPreviousUpstreamError(t *testing.T) {
	base := func() *types.NewAPIError {
		return types.NewError(
			errString("分组 auto 下模型 X 的可用渠道不存在（retry）"),
			types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	// 没有上一次失败 → 不动
	plain := appendPreviousUpstreamError(base(), &relaycommon.RelayInfo{})
	if plain.Error() != "分组 auto 下模型 X 的可用渠道不存在（retry）" {
		t.Fatalf("无上一次失败时不该改写消息，实际 %q", plain.Error())
	}

	// 有上一次上游失败 → 补进消息，且错误码/跳过重试的标记不变
	info := &relaycommon.RelayInfo{}
	info.LastError = types.NewError(errString("status_code=500, internal error"), types.ErrorCodeBadResponseStatusCode)
	got := appendPreviousUpstreamError(base(), info)
	want := "分组 auto 下模型 X 的可用渠道不存在（retry）；上一次尝试的上游错误：status_code=500, internal error"
	if got.Error() != want {
		t.Fatalf("消息没补上上游错误，实际 %q", got.Error())
	}
	if got.GetErrorCode() != types.ErrorCodeGetChannelFailed {
		t.Fatalf("错误码被改动了: %v", got.GetErrorCode())
	}
}

type errString string

func (e errString) Error() string { return string(e) }
