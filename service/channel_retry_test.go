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

// 渠道级重试（渠道设置 retry_status_codes / retry_times）：命中该渠道自己的表时，
// 不受全局重试码表与全局预算限制；本地错误（skip-retry）永远不重试。

func retryPolicyContext(t *testing.T, setting kitdto.ChannelSettings, used []string) *gin.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyChannelId, 63)
	common.SetContextKey(c, constant.ContextKeyChannelSetting, setting)
	c.Set("use_channel", used)
	return c
}

func upstreamRateLimitError() *types.NewAPIError {
	return types.NewError(errors.New("inference exceeds tpm/rpm limit"),
		types.ErrorCodeBadResponseStatusCode, types.ErrOptionWithStatusCode(http.StatusTooManyRequests))
}

func localBucketLimitError() *types.NewAPIError {
	return types.NewError(errors.New("reached the channel rpm limit"),
		types.ErrorCodeRateLimitExceeded, types.ErrOptionWithStatusCode(http.StatusTooManyRequests),
		types.ErrOptionWithSkipRetry())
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
	assert.Nil(t, ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{}))

	times := 5
	policy := ChannelRetryPolicyFromSetting(kitdto.ChannelSettings{RetryTimes: &times})
	assert.NotNil(t, policy)
	assert.False(t, policy.MatchesCode(429), "没配状态码表时不命中任何码")
	assert.Equal(t, 5, policy.Budget(2))

	assert.Equal(t, 2, (&ChannelRetryPolicy{}).Budget(2), "没配次数时跟随全局")
}

func TestChannelRetryAllowedHonorsTableAndBudget(t *testing.T) {
	times := 1
	setting := kitdto.ChannelSettings{RetryStatusCodes: "429", RetryTimes: &times}

	first := retryPolicyContext(t, setting, []string{"63"})
	assert.True(t, ChannelRetryAllowed(first, 63, 429, common.RetryTimes))
	assert.False(t, ChannelRetryAllowed(first, 63, 500, common.RetryTimes), "表外的状态码不按渠道级重试")

	exhausted := retryPolicyContext(t, setting, []string{"63", "63"})
	assert.False(t, ChannelRetryAllowed(exhausted, 63, 429, common.RetryTimes), "该渠道自己的次数已花完")
}

// pinGlobalRetryTable 把全局重试码表固定成线上口径（429 被刻意排除），
// 用完还原，避免影响同包其它用例。
func pinGlobalRetryTable(t *testing.T) {
	t.Helper()
	original := operation_setting.AutomaticRetryStatusCodesToString()
	assert.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(
		"100-199,300-399,401-407,409-428,430-499,502-503,505-523,525-599"))
	t.Cleanup(func() {
		assert.NoError(t, operation_setting.AutomaticRetryStatusCodesFromString(original))
	})
}

func TestDecideRelayRetryWithChannelPolicy(t *testing.T) {
	pinGlobalRetryTable(t)

	times := 3
	setting := kitdto.ChannelSettings{RetryStatusCodes: "429", RetryTimes: &times}

	// 上游 429 + 渠道配了 429：全局预算耗尽也照样重试（不吃全局预算）
	decision := DecideRelayRetry(retryPolicyContext(t, setting, []string{"63"}), upstreamRateLimitError(), 0)
	assert.Equal(t, "retry", decision.Action)
	assert.Equal(t, "channel", decision.Source)

	// 本地桶 429（skip-retry）：渠道配了也不重试，避免原地自旋
	decision = DecideRelayRetry(retryPolicyContext(t, setting, []string{"63"}), localBucketLimitError(), 3)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "non_retryable_error", decision.Reason)

	// 没配策略：上游 429 仍走全局表（表里刻意不含 429 → 不重试）
	decision = DecideRelayRetry(retryPolicyContext(t, kitdto.ChannelSettings{}, []string{"63"}), upstreamRateLimitError(), 3)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "status_not_retryable", decision.Reason)

	// 上界跟着渠道自己的预算抬高
	assert.Equal(t, 3, ChannelRetryCeiling(retryPolicyContext(t, setting, nil), 2))
	assert.Equal(t, 2, ChannelRetryCeiling(retryPolicyContext(t, kitdto.ChannelSettings{}, nil), 2))
}
