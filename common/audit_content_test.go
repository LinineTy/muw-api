package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 渠道 id 只出现在请求体里：handler 必须把 channel_id / channel_ids 显式塞进
// 审计参数，否则模板会渲染成 "Removed channel  from routing for user #25"。
func TestUserChannelBlockAuditContentUsesChannelId(t *testing.T) {
	content, ok := AuditContentEN("user.channel_block", map[string]interface{}{
		"id":         25,
		"channel_id": 9016,
	})
	require.True(t, ok)
	assert.Equal(t, "Removed channel 9016 from routing for user #25", content)

	// 缺少 channel_id 时模板视为参数不全，退回 action 名——这是修复前的表现，
	// 用它守住"别再漏传参数"。
	_, ok = AuditContentEN("user.channel_block", map[string]interface{}{"id": 25})
	assert.False(t, ok)

	batch, ok := AuditContentEN("user.channel_block_batch", map[string]interface{}{
		"id":          25,
		"channel_ids": "9016, 9017",
		"count":       2,
		"added":       1,
	})
	require.True(t, ok)
	assert.Equal(t, "Removed 1 of 2 channels from routing for user #25: 9016, 9017", batch)
}
