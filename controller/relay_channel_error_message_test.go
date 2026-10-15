// @muw-owned
package controller

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// 选不到渠道时，真错当主句（含状态码/错误码），"无可用渠道"只作后缀；
// 没有上一次失败时保持原样。
func TestNoChannelSelectedError(t *testing.T) {
	base := func() *types.NewAPIError {
		return types.NewError(
			errString("分组 auto 下模型 X 的可用渠道不存在（retry）"),
			types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	// 没有上一次失败 → 不动
	plain := buildNoChannelSelectedError(base(), &relaycommon.RelayInfo{})
	if plain.Error() != "分组 auto 下模型 X 的可用渠道不存在（retry）" {
		t.Fatalf("无上一次失败时不该改写消息，实际 %q", plain.Error())
	}

	// 有上一次上游失败 → 真错当主句，错误码与状态码沿用真错
	info := &relaycommon.RelayInfo{}
	info.LastError = types.NewErrorWithStatusCode(
		errString("internal error"), types.ErrorCodeBadResponseStatusCode, 500)
	got := buildNoChannelSelectedError(base(), info)
	want := "internal error（已无可用渠道）"
	if got.Error() != want {
		t.Fatalf("真错没当主句，实际 %q", got.Error())
	}
	if got.GetErrorCode() != types.ErrorCodeBadResponseStatusCode {
		t.Fatalf("错误码没沿用真错: %v", got.GetErrorCode())
	}
	if got.StatusCode != 500 {
		t.Fatalf("状态码没沿用真错: %d", got.StatusCode)
	}

	// 真错是限流时，终局也应是 429 而不是 500
	info2 := &relaycommon.RelayInfo{}
	info2.LastError = types.NewErrorWithStatusCode(
		errString("rps exhausted"), types.ErrorCodeBadResponseStatusCode, 429)
	got2 := buildNoChannelSelectedError(base(), info2)
	if got2.StatusCode != 429 {
		t.Fatalf("限流真错没被透出: %d", got2.StatusCode)
	}
	if got2.Error() != "rps exhausted（已无可用渠道）" {
		t.Fatalf("消息不对: %q", got2.Error())
	}
}

type errString string

func (e errString) Error() string { return string(e) }
