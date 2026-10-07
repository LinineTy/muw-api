// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNotifyUserWebChannelStoresRenderedPlainText 站内消息必须落「已经渲染好的纯文本」：
// 占位符要替换掉，模板里的行内 HTML 不能原样进库。
func TestNotifyUserWebChannelStoresRenderedPlainText(t *testing.T) {
	// 通知频控的阈值由 common.Init() 写入，单测里没走 Init，得自己给一个非零值。
	previousNotifyLimit := constant.NotifyLimitCount
	constant.NotifyLimitCount = 10
	t.Cleanup(func() { constant.NotifyLimitCount = previousNotifyLimit })

	require.NoError(t, model.DB.AutoMigrate(&model.UserNotification{}))
	require.NoError(t, model.DB.Exec("DELETE FROM user_notifications").Error)

	const userId = 9901
	const title = "您的订阅额度即将用尽"
	// 与 service/quota.go 里的订阅额度模板保持一致（4 个占位符：提示语 / 剩余额度 / 链接 ×2）
	content := "{{value}}，当前剩余额度为 {{value}}，为了不影响您的使用，请及时充值。<br/>充值链接：<a href='{{value}}'>{{value}}</a>"
	link := "https://example.com/wallet"
	values := []any{title, "$1.00", link, link}

	err := NotifyUser(userId, "user@example.com", dto.UserSetting{NotifyType: dto.NotifyTypeWeb},
		dto.NewNotify(dto.NotifyTypeQuotaExceed, title, content, values))
	require.NoError(t, err)

	var items []model.UserNotification
	require.NoError(t, model.DB.Where("user_id = ?", userId).Find(&items).Error)
	require.Len(t, items, 1)
	assert.Equal(t, title, items[0].Title)
	assert.Equal(t, title+"，当前剩余额度为 $1.00，为了不影响您的使用，请及时充值。\n充值链接："+link, items[0].Content)
	assert.NotContains(t, items[0].Content, dto.ContentValueParam)
	assert.NotContains(t, items[0].Content, "<a ")
}

// TestRenderPlainTextNotifyPassesPlainContentThrough 纯文本正文（上游巡检摘要这类）
// 不带占位符也不带 HTML：渲染后只做首尾空白收敛，换行保持。
func TestRenderPlainTextNotifyPassesPlainContentThrough(t *testing.T) {
	got := renderPlainTextNotify(dto.NewNotify(dto.NotifyTypeChannelUpdate, "上游模型巡检通知",
		"\n 新增模型 a\n下线模型 b \n", nil))
	assert.Equal(t, "新增模型 a\n下线模型 b", got)
}
