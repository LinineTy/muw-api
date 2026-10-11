// @muw-owned
package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// 渠道级重试：开关 + 在全局码表上追加/消去。
// 与全局重合部分共用；追加的码额外重试；消去的码即使全局可重试也在该渠道停住。

func retryPolicyContext(t *testing.T, setting kitdto.ChannelSettings, used []string) *gin.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyChannelId, 63)
	common.SetContextKey(c, constant.ContextKeyChannelSetting, setting)
	c.Set("use_channel", used)
	return c
}

func upstreamError(code int) *types.NewAPIError {
	return types.NewError(errors.New("upstream failure"),
		types.ErrorCodeBadResponseStatusCode, types.ErrOptionWithStatusCode(code))
}

func localBucketLimitError() *types.NewAPIError {
	return types.NewError(errors.New("reached the channel rpm limit"),
		types.ErrorCodeRateLimitExceeded, types.ErrOptionWithStatusCode(http.StatusTooManyRequests),
		types.ErrOptionWithSkipRetry())
}

// pinGlobalRetryTable 把全局重试码表固定成线上口径（429 被刻意排除），用完还原。
func pinGlobalRetryTable(t *testing.T) {
	t.Helper()
	original := operation_setting.AutomaticRetryStatusCodesToString()
	assert.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(
		"100-199,300-399,401-407,409-428,430-499,502-503,505-523,525-599"))
	t.Cleanup(func() {
		assert.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(original))
	})
}

// pinGlobalRetryTimes 固定全局重试次数（单测里库选项没加载，默认 0 会让"跟随全局"的渠道没有额度）。
func pinGlobalRetryTimes(t *testing.T, times int) {
	t.Helper()
	original := common.RetryTimes
	common.RetryTimes = times
	t.Cleanup(func() { common.RetryTimes = original })
}

func TestParseChannelRetryRanges(t *testing.T) {
	ranges := ParseChannelRetryRanges(" 429 , 500-599 ,abc, 700-600 ,")
	assert.Len(t, ranges, 2)
	assert.Equal(t, 429, ranges[0].Start)
	assert.Equal(t, 500, ranges[1].Start)
	assert.Equal(t, 599, ranges[1].End)
	assert.Nil(t, ParseChannelRetryRanges(""))
}

func TestChannelRetryPolicyFromSetting(t *testing.T) {
	pinGlobalRetryTable(t)
	pinGlobalRetryTimes(t, 2)

	// 开关关着 → 没有策略，一切跟随全局
	assert.Nil(t, ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{RetryAddStatusCodes: "429"}))

	// 开关开着但没配码表 → 与全局表共用
	policy := ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{RetryEnabled: true})
	assert.NotNil(t, policy)
	assert.True(t, policy.MatchesCode(502), "全局表里的码默认共用")
	assert.False(t, policy.MatchesCode(429), "全局表没有、也没追加 → 不重试")
	assert.False(t, policy.MatchesCode(500), "全局表本身就排除 500")

	// 追加
	policy = ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{RetryEnabled: true, RetryAddStatusCodes: "429"})
	assert.True(t, policy.MatchesCode(429))

	// 消去优先
	policy = ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{RetryEnabled: true, RetryRemoveStatusCodes: "502-503"})
	assert.True(t, policy.ExcludesCode(502))
	assert.False(t, policy.MatchesCode(502), "消去的码不再共用")
	assert.True(t, policy.MatchesCode(505), "没被消去的仍然共用")

	times := 5
	assert.Equal(t, 5, (&ChannelRetryPolicy{Enabled: true, Times: &times}).Budget(2))
	assert.Equal(t, 2, (&ChannelRetryPolicy{Enabled: true}).Budget(2), "没配次数时跟随全局")
}

func TestChannelRetryAllowedHonorsBudget(t *testing.T) {
	pinGlobalRetryTable(t)
	pinGlobalRetryTimes(t, 2)
	times := 1
	setting := kitdto.ChannelSettings{RetryEnabled: true, RetryAddStatusCodes: "429", RetryTimes: &times}

	first := retryPolicyContext(t, setting, []string{"63"})
	assert.True(t, ChannelRetryAllowed(first, 63, 429, common.RetryTimes))

	exhausted := retryPolicyContext(t, setting, []string{"63", "63"})
	assert.False(t, ChannelRetryAllowed(exhausted, 63, 429, common.RetryTimes), "该渠道自己的次数已花完")
}

func TestDecideRelayRetryWithChannelPolicy(t *testing.T) {
	pinGlobalRetryTable(t)
	pinGlobalRetryTimes(t, 2)

	// 开关开 + 追加 429：上游 429 也重试，且全局预算耗尽也照样重试
	setting := kitdto.ChannelSettings{RetryEnabled: true, RetryAddStatusCodes: "429"}
	decision := DecideRelayRetry(retryPolicyContext(t, setting, []string{"63"}), upstreamError(http.StatusTooManyRequests), 0)
	assert.Equal(t, "retry", decision.Action)
	assert.Equal(t, "channel", decision.Source)

	// 开关开 + 与全局共用的码（502 在全局表里）：照旧重试，来源标记为渠道
	decision = DecideRelayRetry(retryPolicyContext(t, kitdto.ChannelSettings{RetryEnabled: true}, []string{"63"}), upstreamError(http.StatusBadGateway), 3)
	assert.Equal(t, "retry", decision.Action)
	assert.Equal(t, "channel", decision.Source)

	// 开关开 + 消去 502-503：即使全局表能重试，该渠道也停住
	veto := kitdto.ChannelSettings{RetryEnabled: true, RetryRemoveStatusCodes: "502-503"}
	decision = DecideRelayRetry(retryPolicyContext(t, veto, []string{"63"}), upstreamError(http.StatusBadGateway), 3)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "channel_retry_excluded", decision.Reason)

	// 开关关：上游 429 仍走全局表（表里刻意不含 429 → 不重试）
	decision = DecideRelayRetry(retryPolicyContext(t, kitdto.ChannelSettings{}, []string{"63"}), upstreamError(http.StatusTooManyRequests), 3)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "status_not_retryable", decision.Reason)

	// 本地桶 429（skip-retry）：开了开关也不重试，避免原地自旋
	decision = DecideRelayRetry(retryPolicyContext(t, setting, []string{"63"}), localBucketLimitError(), 3)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "non_retryable_error", decision.Reason)

	// 上界跟着渠道自己的预算抬高
	times := 3
	withTimes := kitdto.ChannelSettings{RetryEnabled: true, RetryTimes: &times}
	assert.Equal(t, 3, ChannelRetryCeiling(retryPolicyContext(t, withTimes, nil), 2))
	assert.Equal(t, 2, ChannelRetryCeiling(retryPolicyContext(t, kitdto.ChannelSettings{}, nil), 2))
}
