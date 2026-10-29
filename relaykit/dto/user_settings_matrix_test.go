package dto

import (
	"reflect"
	"testing"
)

// 类型 × 渠道矩阵：没配过的类型沿用渠道总闸，配过的类型取交集，站内列恒在。
func TestEffectiveChannels(t *testing.T) {
	base := UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeBark}}
	cases := []struct {
		name string
		in   UserSetting
		typ  string
		want []string
	}{
		{"没配矩阵 → 全用", base, NotifyTypeQuotaExceed, []string{NotifyTypeEmail, NotifyTypeBark, NotifyTypeWeb}},
		{
			"只留邮件",
			UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeBark}, NotifyMatrix: map[string][]string{NotifyTypeModelChange: {NotifyTypeEmail}}},
			NotifyTypeModelChange, []string{NotifyTypeEmail, NotifyTypeWeb},
		},
		{
			"矩阵列了未启用渠道 → 不出现",
			UserSetting{NotifyTypes: []string{NotifyTypeEmail}, NotifyMatrix: map[string][]string{NotifyTypeModelChange: {NotifyTypeEmail, NotifyTypeGotify}}},
			NotifyTypeModelChange, []string{NotifyTypeEmail, NotifyTypeWeb},
		},
		{
			"矩阵里漏掉站内 → 仍然补回",
			UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeWeb}, NotifyMatrix: map[string][]string{NotifyTypeModelChange: {NotifyTypeEmail}}},
			NotifyTypeModelChange, []string{NotifyTypeEmail, NotifyTypeWeb},
		},
		{
			"渠道通知的后缀类型按分类找矩阵",
			UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeBark}, NotifyMatrix: map[string][]string{NotifyTypeChannelUpdate: {NotifyTypeBark}}},
			"channel_update_42_disabled", []string{NotifyTypeBark, NotifyTypeWeb},
		},
		{
			"矩阵里全是非法值 → 只剩站内",
			UserSetting{NotifyTypes: []string{NotifyTypeEmail}, NotifyMatrix: map[string][]string{NotifyTypeModelChange: {"nope"}}},
			NotifyTypeModelChange, []string{NotifyTypeWeb},
		},
	}
	for _, c := range cases {
		if got := c.in.EffectiveChannels(c.typ); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: EffectiveChannels() = %v，期望 %v", c.name, got, c.want)
		}
	}
}

func TestNotifyCategory(t *testing.T) {
	cases := map[string]string{
		"channel_update_42_disabled": NotifyTypeChannelUpdate,
		"channel_update":             NotifyTypeChannelUpdate,
		"quota_exceed":               NotifyTypeQuotaExceed,
		"model_change":               NotifyTypeModelChange,
	}
	for in, want := range cases {
		if got := NotifyCategory(in); got != want {
			t.Errorf("NotifyCategory(%q) = %q，期望 %q", in, got, want)
		}
	}
}
