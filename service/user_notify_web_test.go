// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// 站内消息是普通通道：没勾就不落库（用户可以在设置里关掉）。
func TestNotifyUserSkipsInAppWhenWebNotSelected(t *testing.T) {
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9902
	err := NotifyUser(userId, "", dto.UserSetting{NotifyType: dto.NotifyTypeEmail},
		dto.NewNotify(dto.NotifyTypeQuotaExceed, "额度用尽", "已用尽", nil))
	require.NoError(t, err)

	var n int64
	require.NoError(t, model.DB.Model(&model.UserNotification{}).Where("user_id = ?", userId).Count(&n).Error)
	require.EqualValues(t, 0, n, "没勾站内消息就不该落库")
}

// 选 web 时只能落一条，不能因为"统一落库"再写第二条。
func TestNotifyUserWebChannelDoesNotDoubleWrite(t *testing.T) {
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9903
	err := NotifyUser(userId, "", dto.UserSetting{NotifyType: dto.NotifyTypeWeb},
		dto.NewNotify(dto.NotifyTypeAccountProbe, "账户探测失败", "渠道 10 返回 400", nil))
	require.NoError(t, err)

	var n int64
	require.NoError(t, model.DB.Model(&model.UserNotification{}).Where("user_id = ?", userId).Count(&n).Error)
	require.EqualValues(t, 1, n)
}
