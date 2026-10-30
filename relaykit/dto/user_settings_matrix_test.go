package dto

import (
	"reflect"
	"testing"
)

// 站点决定「哪类通知走哪些渠道」，用户只配接收方式：
// EffectiveChannels 不再看矩阵，历史数据留在库里也不影响投递。
func TestEffectiveChannels(t *testing.T) {
	cases := []struct {
		name string
		in   UserSetting
		typ  string
		want []string
	}{
		{
			name: "没有矩阵 → 用渠道总闸，站内恒在",
			in:   UserSetting{NotifyTypes: []string{NotifyTypeEmail, NotifyTypeBark}},
			typ:  NotifyTypeQuotaExceed,
			want: []string{NotifyTypeEmail, NotifyTypeBark, NotifyTypeWeb},
		},
		{
			name: "历史矩阵留了「只发邮件」→ 仍然按渠道总闸投递",
			in: UserSetting{
				NotifyTypes:  []string{NotifyTypeEmail, NotifyTypeBark},
				NotifyMatrix: map[string][]string{NotifyTypeModelChange: {NotifyTypeEmail}},
			},
			typ:  NotifyTypeModelChange,
			want: []string{NotifyTypeEmail, NotifyTypeBark, NotifyTypeWeb},
		},
		{
			name: "带后缀的渠道通知同样忽略矩阵",
			in: UserSetting{
				NotifyTypes:  []string{NotifyTypeEmail, NotifyTypeBark},
				NotifyMatrix: map[string][]string{NotifyTypeChannelUpdate: {NotifyTypeBark}},
			},
			typ:  "channel_update_42_disabled",
			want: []string{NotifyTypeEmail, NotifyTypeBark, NotifyTypeWeb},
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
