// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// 多选累加：一次通知要同时投递所有勾选的通道。这里用「web + 一个没配地址的 bark」验证
// 站内照常落库、缺配置的通道只跳过不影响其它通道。
func TestNotifyUserDeliversToEverySelectedChannel(t *testing.T) {
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9904
	setting := dto.UserSetting{
		NotifyType:  dto.NotifyTypeWeb,
		NotifyTypes: []string{dto.NotifyTypeWeb, dto.NotifyTypeBark},
	}
	err := NotifyUser(userId, "user@example.com", setting,
		dto.NewNotify(dto.NotifyTypeAccountProbe, "多通道", "正文", nil))
	require.NoError(t, err, "缺 bark 地址只应跳过该通道，不能报错")

	var n int64
	require.NoError(t, model.DB.Model(&model.UserNotification{}).Where("user_id = ?", userId).Count(&n).Error)
	require.EqualValues(t, 1, n, "站内消息只落一条")
}

// 历史单选数据（notify_type=email）必须继续按原来的一个通道投递，不能被多选改造弄丢。
func TestNotifyUserLegacySingleTypeStillWorks(t *testing.T) {
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9905
	err := NotifyUser(userId, "user@example.com", dto.UserSetting{NotifyType: dto.NotifyTypeWeb},
		dto.NewNotify(dto.NotifyTypeQuotaExceed, "旧数据", "正文", nil))
	require.NoError(t, err)

	var n int64
	require.NoError(t, model.DB.Model(&model.UserNotification{}).Where("user_id = ?", userId).Count(&n).Error)
	require.EqualValues(t, 1, n)
}
