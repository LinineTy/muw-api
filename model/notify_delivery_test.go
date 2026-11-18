// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReserveNotifyDeliveryIsIdempotent(t *testing.T) {
	db := openRedemptionTestDB(t)
	require.NoError(t, db.AutoMigrate(&NotifyDelivery{}))

	ok, err := ReserveNotifyDelivery("topup_success", "topup:EPAY1", 7)
	require.NoError(t, err)
	assert.True(t, ok)

	again, err := ReserveNotifyDelivery("topup_success", "topup:EPAY1", 7)
	require.NoError(t, err)
	assert.False(t, again, "同一事件的重复投递必须被挡住")

	otherUser, err := ReserveNotifyDelivery("topup_success", "topup:EPAY1", 8)
	require.NoError(t, err)
	assert.True(t, otherUser, "不同用户各自一份")

	otherType, err := ReserveNotifyDelivery("redemption_claim", "topup:EPAY1", 7)
	require.NoError(t, err)
	assert.True(t, otherType, "幂等键按类型隔离")

	_, err = ReserveNotifyDelivery("", "x", 7)
	assert.Error(t, err)
}
