// @muw-owned
package service

import (
	"strings"
	"testing"
)

func TestAdminNoticeBodyHTML(t *testing.T) {
	got := adminNoticeBodyHTML("第一行\n<b>粗体</b> & 符号")
	if !strings.Contains(got, "第一行<br>") {
		t.Fatalf("换行没有保留：%s", got)
	}
	if strings.Contains(got, "<b>") {
		t.Fatalf("HTML 没有转义：%s", got)
	}
	if !strings.Contains(got, "&amp;") {
		t.Fatalf("& 没有转义：%s", got)
	}
}
