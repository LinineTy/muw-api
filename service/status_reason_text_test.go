// @muw-owned
package service

import (
	"strings"
	"testing"
)

func TestStatusReasonText(t *testing.T) {
	cases := map[string]string{
		CodingPlanExhaustedReason: "编码套餐额度耗尽",
		CodingPlanRecoveredReason: "编码套餐额度已恢复",
		// 表外的动态原因不翻译，原样透出。
		"invalid token (401)": "invalid token (401)",
		"":                    "",
	}
	for in, want := range cases {
		if got := StatusReasonText(in); got != want {
			t.Fatalf("StatusReasonText(%q) = %q, want %q", in, got, want)
		}
	}
	// 标记本身不能被改动：库里的值、来源迁移、恢复判定都按原字符串比较。
	if CodingPlanRecoveredReason != "coding plan quota recovered" {
		t.Fatalf("marker changed: %q", CodingPlanRecoveredReason)
	}
}

func TestAccountStatusNotifyText(t *testing.T) {
	subject, body := accountStatusNotifyText("Zhipu (Frp Repost)", 42, true, CodingPlanRecoveredReason, 3)
	if strings.Contains(body, CodingPlanRecoveredReason) {
		t.Fatalf("body still carries the raw marker: %q", body)
	}
	want := "恢复原因：编码套餐额度已恢复"
	if !strings.Contains(body, want) {
		t.Fatalf("body = %q, want it to contain %q", body, want)
	}
	if !strings.Contains(subject, "#42 Zhipu (Frp Repost)") {
		t.Fatalf("subject = %q", subject)
	}

	_, disabled := accountStatusNotifyText("Zhipu (Frp Repost)", 42, false, CodingPlanExhaustedReason, 2)
	if !strings.Contains(disabled, "停用原因：编码套餐额度耗尽") {
		t.Fatalf("disabled body = %q", disabled)
	}
	// 表外的动态原因原样透出，不吞掉上游报错。
	_, raw := accountStatusNotifyText("a", 1, false, "invalid token (401)", 0)
	if !strings.Contains(raw, "停用原因：invalid token (401)") {
		t.Fatalf("raw reason body = %q", raw)
	}
}
