// @muw-owned
package notification_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 系统邮件的站点覆盖：没配就用内置文案（返回空串），配了就把占位符换掉。
func TestSystemOverrideRendersPlaceholders(t *testing.T) {
	require.NoError(t, SetOverridesFromJSONString(""))
	t.Cleanup(func() { _ = SetOverridesFromJSONString("") })

	if subject, body := SystemOverride("mail_verification", map[string]string{"code": "123456"}); subject != "" || body != "" {
		t.Fatalf("no override should render nothing, got %q / %q", subject, body)
	}

	require.NoError(t, SetOverridesFromJSONString(`{
		"mail_verification": {
			"subject": "{{site}} 验证码",
			"body": "你的验证码是 {{code}}，{{minutes}} 分钟内有效。"
		}
	}`))

	subject, body := SystemOverride("mail_verification", map[string]string{"code": "654321", "minutes": "10"})
	assert.Equal(t, "验证码", subject[len(subject)-len("验证码"):])
	assert.Contains(t, body, "654321")
	assert.Contains(t, body, "10")
	assert.NotContains(t, body, "{{")
}

// 只改主题不改正文时，正文必须交回给调用方用内置文案。
func TestSystemOverridePartial(t *testing.T) {
	require.NoError(t, SetOverridesFromJSONString(`{"mail_binding": {"subject": "绑定验证码"}}`))
	t.Cleanup(func() { _ = SetOverridesFromJSONString("") })

	subject, body := SystemOverride("mail_binding", map[string]string{"code": "1"})
	assert.Equal(t, "绑定验证码", subject)
	assert.Empty(t, body, "body must stay empty so the caller keeps the built-in copy")
}

// 验证码/重置链接是这类邮件唯一的价值，删掉就必须拒绝保存；
// 事务性邮件也不允许整站停发。
func TestSystemMailValidation(t *testing.T) {
	cases := []struct {
		name string
		typ  string
		ov   Override
		want string
	}{
		{"missing code", "mail_verification", Override{Body: "验证码见上"}, "必须包含 {{code}}"},
		{"missing link", "mail_password_reset", Override{Body: "请到站点重置密码"}, "必须包含 {{link}}"},
		{"cannot disable", "mail_verification", Override{Disabled: true}, "不能整站停发"},
	}
	for _, tc := range cases {
		err := ValidateOverride(tc.typ, tc.ov)
		require.Error(t, err, tc.name)
		assert.Contains(t, err.Error(), tc.want, tc.name)
	}

	require.NoError(t, ValidateOverride("mail_verification", Override{
		Subject: "{{site}} 验证码",
		Body:    "验证码 {{code}}，{{minutes}} 分钟内有效。",
	}))
	// 安全提醒没有必需占位符，改正文即可
	require.NoError(t, ValidateOverride("mail_security_notice", Override{Body: "你的账号发生了变更：{{event}}"}))
}

// 投递失败留痕：新的在前，超过上限丢最旧的。
func TestRecordDeliveryFailureKeepsNewestFirst(t *testing.T) {
	ClearDeliveryFailuresForTest()
	t.Cleanup(ClearDeliveryFailuresForTest)

	RecordDeliveryFailure("quota_exceed", "email", "smtp: connection refused")
	RecordDeliveryFailure("channel_update", "webhook", "timeout")

	failures := RecentDeliveryFailures()
	require.Len(t, failures, 2)
	assert.Equal(t, "channel_update", failures[0].Type)
	assert.Equal(t, "email", failures[1].Channel)

	for i := 0; i < maxDeliveryFailures+10; i++ {
		RecordDeliveryFailure("quota_exceed", "bark", "boom")
	}
	assert.Len(t, RecentDeliveryFailures(), maxDeliveryFailures)
}
