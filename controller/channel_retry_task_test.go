// @muw-owned
package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// 任务中继链路同样遵守渠道级重试的"消去"：被消去的状态码在该渠道上永不重试。

func taskRetryContext(t *testing.T, setting kitdto.ChannelSettings) *gin.Context {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/video/generations", nil)
	common.SetContextKey(c, constant.ContextKeyChannelId, 63)
	common.SetContextKey(c, constant.ContextKeyChannelSetting, setting)
	c.Set("use_channel", []string{"63"})
	return c
}

func TestDecideTaskRetryHonorsChannelRetryExclusion(t *testing.T) {
	accepted := kitdto.ChannelSettings{RetryEnabled: true, RetryRemoveStatusCodes: "429"}

	// 没配渠道级策略：429 照旧可重试（任务链路的既有行为）
	decision := decideTaskRetry(taskRetryContext(t, kitdto.ChannelSettings{}),
		&taskdto.TaskError{StatusCode: http.StatusTooManyRequests}, 2)
	assert.Equal(t, "retry", decision.Action)

	// 渠道级消去 429：任务链路也不再重试
	decision = decideTaskRetry(taskRetryContext(t, accepted),
		&taskdto.TaskError{StatusCode: http.StatusTooManyRequests}, 2)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "channel_retry_excluded", decision.Reason)

	// 任务已被上游受理（NoRetry）优先级最高，不会被渠道级策略翻回来
	decision = decideTaskRetry(taskRetryContext(t, accepted),
		&taskdto.TaskError{StatusCode: http.StatusTooManyRequests, NoRetry: true}, 2)
	assert.Equal(t, "stop", decision.Action)
	assert.Equal(t, "task_accepted", decision.Reason)
}
