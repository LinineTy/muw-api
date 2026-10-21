package dto

import (
	"reflect"
	"testing"
)

// 通知方式改成可多选累加后，投递通道的解析规则：notify_types 优先、非法值与重复丢弃、
// 没有多选时回落到历史单选字段，两者都空则沿用历史默认 email。
func TestEffectiveNotifyTypes(t *testing.T) {
	cases := []struct {
		name string
		in   UserSetting
		want []string
	}{
		{"多选：原样返回", UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeBark}}, []string{NotifyTypeEmail, NotifyTypeBark}},
		{"多选：去重保序", UserSetting{NotifyTypes: []string{NotifyTypeBark, NotifyTypeEmail, NotifyTypeBark}}, []string{NotifyTypeBark, NotifyTypeEmail}},
		{"多选：丢弃非法值", UserSetting{NotifyTypes: []string{"nope", NotifyTypeWeb}}, []string{NotifyTypeWeb}},
		{"多选为空 → 回落单选", UserSetting{NotifyType: NotifyTypeGotify}, []string{NotifyTypeGotify}},
		{"全空 → 默认邮件 + 站内", UserSetting{}, []string{NotifyTypeEmail, NotifyTypeWeb}},
		{"单选非法 → 默认邮件 + 站内", UserSetting{NotifyType: "nope"}, []string{NotifyTypeEmail, NotifyTypeWeb}},
	}
	for _, c := range cases {
		if got := c.in.EffectiveNotifyTypes(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: EffectiveNotifyTypes() = %v，期望 %v", c.name, got, c.want)
		}
	}
}
