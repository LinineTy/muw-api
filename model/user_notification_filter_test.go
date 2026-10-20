// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func seedTypedNotification(t *testing.T, userId int, notifyType string, readAt int64) {
	t.Helper()
	item := &UserNotification{
		UserId:    userId,
		Type:      notifyType,
		Title:     notifyType,
		Content:   notifyType,
		CreatedAt: common.GetTimestamp(),
		ReadAt:    readAt,
	}
	require.NoError(t, DB.Create(item).Error)
}

// 消息窗口按类型分栏：type 过滤只影响 items，total/unread/counts 始终是全量口径
// （角标与「清空已读」的判据不能被当前分栏带偏）。
func TestGetUserNotificationsFiltersByTypeAndKeepsGlobalCounts(t *testing.T) {
	openUserNotificationTestDB(t)

	seedTypedNotification(t, 7, "quota_exceed", 0)
	seedTypedNotification(t, 7, "quota_exceed", 100)
	seedTypedNotification(t, 7, "account_probe", 0)
	seedTypedNotification(t, 7, "channel_update", 0)
	seedTypedNotification(t, 8, "quota_exceed", 0) // 别人的消息不能混进来

	page, err := GetUserNotifications(7, 1, 20, false, "")
	require.NoError(t, err)
	require.EqualValues(t, 4, page.Total)
	require.EqualValues(t, 3, page.Unread)
	require.Len(t, page.Items, 4)
	require.Len(t, page.Counts, 3)

	byType := map[string]UserNotificationTypeCount{}
	for _, c := range page.Counts {
		byType[c.Type] = c
	}
	require.EqualValues(t, 2, byType["quota_exceed"].Total)
	require.EqualValues(t, 1, byType["quota_exceed"].Unread)
	require.EqualValues(t, 1, byType["account_probe"].Unread)

	filtered, err := GetUserNotifications(7, 1, 20, false, "quota_exceed")
	require.NoError(t, err)
	require.Len(t, filtered.Items, 2)
	for _, it := range filtered.Items {
		require.Equal(t, "quota_exceed", it.Type)
	}
	// 全量口径不随过滤变化
	require.EqualValues(t, 4, filtered.Total)
	require.EqualValues(t, 3, filtered.Unread)
	require.Len(t, filtered.Counts, 3)

	unreadOnly, err := GetUserNotifications(7, 1, 20, true, "account_probe")
	require.NoError(t, err)
	require.Len(t, unreadOnly.Items, 1)
}
