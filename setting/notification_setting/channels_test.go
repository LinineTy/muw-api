// @muw-owned
package notification_setting

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// 站点整条通道开关：缺省全开，只有显式 false 才关；未知通道一律拒绝。
func TestChannelStates(t *testing.T) {
	t.Cleanup(func() { _ = SetChannelStatesFromJSONString("") })

	if !ChannelEnabled(dto.NotifyTypeEmail) {
		t.Fatal("未配置时通道应默认开启")
	}
	if err := SetChannelStatesFromJSONString(`{"email":false}`); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if ChannelEnabled(dto.NotifyTypeEmail) {
		t.Fatal("显式 false 后该通道应关闭")
	}
	if !ChannelEnabled(dto.NotifyTypeWeb) {
		t.Fatal("没提到的通道应保持开启")
	}
	if _, err := ParseChannelStates(`{"pigeon":false}`); err == nil {
		t.Fatal("未知通道应当报错")
	}

	encoded, err := EncodeChannelStates(map[string]bool{
		dto.NotifyTypeEmail: false,
		dto.NotifyTypeBark:  true,
	})
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	if encoded != `{"email":false}` {
		t.Fatalf("只应持久化被关掉的通道，实际 %s", encoded)
	}
	allOn, err := EncodeChannelStates(map[string]bool{dto.NotifyTypeEmail: true})
	if err != nil || allOn != "{}" {
		t.Fatalf("全部开启时应存空对象，实际 %s (%v)", allOn, err)
	}
}

// 站内消息是锁定的那一列：用户侧无论如何都关不掉。
func TestChannelLocked(t *testing.T) {
	if !ChannelLocked(dto.NotifyTypeWeb) {
		t.Fatal("站内消息应锁定")
	}
	for _, key := range []string{dto.NotifyTypeEmail, dto.NotifyTypeWebhook, dto.NotifyTypeBark, dto.NotifyTypeGotify} {
		if ChannelLocked(key) {
			t.Fatalf("%s 不应锁定", key)
		}
	}
	if IsChannel("pigeon") {
		t.Fatal("未知通道不应被承认")
	}
}

// 邮件外壳：默认就启用（预置版式）；显式关闭才原样返回；正文分段与链接着色都要照顾到。
func TestEmailShell(t *testing.T) {
	t.Cleanup(func() { _ = SetEmailShellFromJSONString("") })

	body := "<p>正文</p>"
	subject := "额度不足提醒"
	if err := SetEmailShellFromJSONString(""); err != nil {
		t.Fatalf("空配置应回到默认：%v", err)
	}
	out := ApplyEmailShell(subject, body)
	for _, want := range []string{"max-width:560px", defaultShellColor, body, subject, common.SystemName} {
		if !strings.Contains(out, want) {
			t.Fatalf("默认版式里缺少 %q", want)
		}
	}

	if err := SetEmailShellFromJSONString(`{"enabled":false}`); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if got := ApplyEmailShell(subject, body); got != body {
		t.Fatalf("关闭后不应改内容，实际 %s", got)
	}

	if err := SetEmailShellFromJSONString(`{"enabled":true,"accent":"#ff0000","header":"<b>页头</b>","footer":"签名页脚"}`); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	out = ApplyEmailShell(subject, body)
	for _, want := range []string{"#ff0000", "<b>页头</b>", "签名页脚", body} {
		if !strings.Contains(out, want) {
			t.Fatalf("外壳里缺少 %q", want)
		}
	}

	for _, bad := range []string{
		`{"enabled":true,"accent":"red"}`,
		`{"enabled":true,"footer":"<script>x</script>"}`,
		`{"enabled":true,"footer":"<iframe></iframe>"}`,
	} {
		if _, err := ParseEmailShell(bad); err == nil {
			t.Fatalf("应拒绝：%s", bad)
		}
	}
}

// 纯文本正文要按空行分段、单换行转 <br>，否则邮件里会挤成一整段。
func TestEmailShellPlainTextBody(t *testing.T) {
	t.Cleanup(func() { _ = SetEmailShellFromJSONString("") })
	_ = SetEmailShellFromJSONString("")

	out := ApplyEmailShell("标题", "第一段第一行\n第一段第二行\n\n第二段")
	for _, want := range []string{"<p style=\"margin:0 0 14px 0\">第一段第一行<br>第一段第二行</p>", "<p style=\"margin:0 0 14px 0\">第二段</p>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("分段结果里缺少 %q，实际 %s", want, out)
		}
	}

	// HTML 正文不能被改写
	htmlBody := "<p>已排版<a href=\"https://example.com\">链接</a></p>"
	out = ApplyEmailShell("标题", htmlBody)
	if !strings.Contains(out, `href="https://example.com"`) || !strings.Contains(out, defaultShellColor+`;text-decoration:underline`) {
		t.Fatalf("HTML 正文应保留并给链接着色，实际 %s", out)
	}
}
