package model_guard

import (
	"testing"
	"time"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, loc)
	if err != nil {
		t.Fatalf("parse %s: %v", value, err)
	}
	return parsed
}

// 工作日 14:00–18:00：14:00 含、18:00 不含，周末整天不命中。
func TestRuleCoversNowWeekdayWindow(t *testing.T) {
	rule := Rule{
		Id:      "peak",
		Enabled: true,
		Models:  []string{"GLM-5.3"},
		When: When{
			Type:     TypeTime,
			Days:     []int{1, 2, 3, 4, 5},
			From:     "14:00",
			To:       "18:00",
			Timezone: "Asia/Shanghai",
		},
	}

	cases := []struct {
		when string
		want bool
	}{
		{"2026-10-30 13:59", false}, // 周五，差一分钟
		{"2026-10-30 14:00", true},  // 起点含
		{"2026-10-30 17:59", true},
		{"2026-10-30 18:00", false}, // 终点不含
		{"2026-10-31 15:00", false}, // 周六
		{"2026-11-02 15:00", true},  // 周一
	}
	for _, tc := range cases {
		matched, end := rule.CoversNow(at(t, tc.when))
		if matched != tc.want {
			t.Fatalf("%s: matched=%v want %v", tc.when, matched, tc.want)
		}
		if matched && end.Format("15:04") != "18:00" {
			t.Fatalf("%s: end=%v want 18:00", tc.when, end)
		}
	}
}

// 跨零点窗口（22:00–02:00）的星期按「开始那天」算。
func TestRuleCoversNowOvernightWindow(t *testing.T) {
	rule := Rule{
		Id:      "night",
		Enabled: true,
		Models:  []string{"X"},
		When: When{
			Type: TypeTime,
			Days: []int{5}, // 只有周五开始
			From: "22:00",
			To:   "02:00",
		},
	}

	cases := []struct {
		when string
		want bool
	}{
		{"2026-10-30 21:59", false}, // 周五，还没开始
		{"2026-10-30 22:00", true},  // 周五 22:00 开始
		{"2026-10-31 01:30", true},  // 周六凌晨，仍属周五这轮
		{"2026-10-31 02:00", false}, // 结束
		{"2026-10-31 23:00", false}, // 周六 23:00，周六不是起始日
	}
	for _, tc := range cases {
		matched, _ := rule.CoversNow(at(t, tc.when))
		if matched != tc.want {
			t.Fatalf("%s: matched=%v want %v", tc.when, matched, tc.want)
		}
	}
}

// 模型名比对忽略大小写与前后空格；余量规则不参与 CoversNow。
func TestRuleCoversModelAndQuotaIgnoredByTime(t *testing.T) {
	rule := Rule{Models: []string{" GLM-5.3 "}}
	if !rule.CoversModel("glm-5.3") {
		t.Fatal("should match case-insensitively")
	}
	if rule.CoversModel("GLM-5.2") {
		t.Fatal("should not match a different model")
	}
	quota := Rule{When: When{Type: TypeQuota, UsedGte: 70}}
	if matched, _ := quota.CoversNow(time.Now()); matched {
		t.Fatal("quota rules never match on time alone")
	}
}

// 没填释放值时自动给 10 个点的滞回带；非法输入必须被拦下。
func TestNormalizeAndValidate(t *testing.T) {
	rules := Normalize([]Rule{{
		Models:  []string{" GLM-5.3 ", ""},
		Enabled: true,
		When:    When{Type: " QUOTA ", UsedGte: 70, Accounts: []int{3}},
	}})
	if len(rules) != 1 || rules[0].Id == "" {
		t.Fatalf("id should be generated: %+v", rules)
	}
	if rules[0].When.Type != TypeQuota {
		t.Fatalf("type should be lower-cased: %q", rules[0].When.Type)
	}
	if rules[0].When.ReleaseBelow != 60 {
		t.Fatalf("release_below default = %v, want 60", rules[0].When.ReleaseBelow)
	}
	if len(rules[0].Models) != 1 {
		t.Fatalf("blank models should be dropped: %v", rules[0].Models)
	}
	if err := Validate(rules); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}

	bad := []struct {
		name string
		rule Rule
	}{
		{"no models", Rule{Id: "a", Models: nil, When: When{Type: TypeQuota, UsedGte: 70, ReleaseBelow: 60}}},
		{"bad type", Rule{Id: "b", Models: []string{"X"}, When: When{Type: "cron"}}},
		{"no days", Rule{Id: "c", Models: []string{"X"}, When: When{Type: TypeTime, From: "14:00", To: "18:00"}}},
		{"bad clock", Rule{Id: "d", Models: []string{"X"}, When: When{Type: TypeTime, Days: []int{1}, From: "24:00", To: "18:00"}}},
		{"same clock", Rule{Id: "e", Models: []string{"X"}, When: When{Type: TypeTime, Days: []int{1}, From: "14:00", To: "14:00"}}},
		{"quota without accounts", Rule{Id: "h", Models: []string{"X"}, When: When{Type: TypeQuota, UsedGte: 70, ReleaseBelow: 60}}},
		{"channel rule without channels", Rule{Id: "i", Target: TargetChannel, When: When{Type: TypeTime, Days: []int{1}, From: "14:00", To: "18:00"}}},
		{"unknown target", Rule{Id: "j", Target: "whatever", Models: []string{"X"}, When: When{Type: TypeTime, Days: []int{1}, From: "14:00", To: "18:00"}}},
		{"used out of range", Rule{Id: "f", Models: []string{"X"}, When: When{Type: TypeQuota, Accounts: []int{3}, UsedGte: 0, ReleaseBelow: 0}}},
		{"release above used", Rule{Id: "g", Models: []string{"X"}, When: When{Type: TypeQuota, Accounts: []int{3}, UsedGte: 70, ReleaseBelow: 80}}},
	}
	for _, tc := range bad {
		if err := Validate([]Rule{tc.rule}); err == nil {
			t.Fatalf("%s should be rejected", tc.name)
		}
	}
}
