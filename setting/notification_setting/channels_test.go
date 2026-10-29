// @muw-owned
package notification_setting

import (
	"strings"
	"testing"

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

// 邮件外壳：未启用原样返回；启用后套上主色、页头与页脚；坏配置保存前就要被挡住。
func TestEmailShell(t *testing.T) {
	t.Cleanup(func() { _ = SetEmailShellFromJSONString("") })

	body := "<p>正文</p>"
	if got := ApplyEmailShell(body); got != body {
		t.Fatalf("未启用时不应改内容，实际 %s", got)
	}

	if err := SetEmailShellFromJSONString(`{"enabled":true,"accent":"#ff0000","header":"<b>页头</b>","footer":"签名页脚"}`); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	out := ApplyEmailShell(body)
	for _, want := range []string{"#ff0000", "<b>页头</b>", "签名页脚", body} {
		if !strings.Contains(out, want) {
			t.Fatalf("外壳里缺少 %q：%s", want, out)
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
