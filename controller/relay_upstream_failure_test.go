// @muw-owned
package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// 终局被本站闸门拒绝时，只有"真的打到过上游"才补记健康度。
func TestShouldBackfillUpstreamFailure(t *testing.T) {
	channel := &model.Channel{Id: 7}
	upstreamErr := types.NewError(nil, types.ErrorCodeBadResponseStatusCode)

	assert.True(t, shouldBackfillUpstreamFailure(channel, upstreamErr, 1))

	// 选路阶段就被拒：没有渠道、没有上游错误、没有上游尝试。
	assert.False(t, shouldBackfillUpstreamFailure(nil, upstreamErr, 1))
	assert.False(t, shouldBackfillUpstreamFailure(channel, nil, 1))
	assert.False(t, shouldBackfillUpstreamFailure(channel, upstreamErr, 0))
}
