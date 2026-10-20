// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// 站内消息必须与外部通道解耦：用户选了 email（甚至没配邮箱）时，网页「消息」窗口
// 仍然要有这条记录（2026-10-21 之前选了邮件就永远收不到站内消息）。
func TestNotifyUserStoresInAppEvenWhenExternalChannelChosen(t *testing.T) {
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9902
	err := NotifyUser(userId, "", dto.UserSetting{NotifyType: dto.NotifyTypeEmail},
		dto.NewNotify(dto.NotifyTypeQuotaExceed, "额度用尽", "已用尽", nil))
	require.NoError(t, err)

	var items []model.UserNotification
	require.NoError(t, model.DB.Where("user_id = ?", userId).Find(&items).Error)
	require.Len(t, items, 1, "选了 email 也必须落一条站内消息")
	require.Equal(t, dto.NotifyTypeQuotaExceed, items[0].Type)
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
