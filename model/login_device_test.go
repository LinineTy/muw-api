// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordLoginDevice(t *testing.T) {
	db := openRedemptionTestDB(t)
	require.NoError(t, db.AutoMigrate(&UserLoginDevice{}))

	isNew, others, err := RecordLoginDevice(1, "203.0.113.7", "hash-a")
	require.NoError(t, err)
	assert.True(t, isNew)
	assert.Zero(t, others, "第一次登录没有历史设备")

	isNew, others, err = RecordLoginDevice(1, "203.0.113.7", "hash-a")
	require.NoError(t, err)
	assert.False(t, isNew, "同一组合不是新设备")
	assert.Zero(t, others)

	isNew, others, err = RecordLoginDevice(1, "198.51.100.9", "hash-b")
	require.NoError(t, err)
	assert.True(t, isNew)
	assert.Equal(t, int64(1), others, "已有 1 台设备时才需要提醒")
}
