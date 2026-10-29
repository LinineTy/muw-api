// @muw-owned
// 邮件全局外壳：所有出站邮件共用的顶部/底部与主色。
//
// 单条通知的正文仍然由各自的模板决定（见 notification_setting.Override），
// 外壳只负责「同一套版式」：换站点名、换配色、加签名，都不必再动每一条模板。
// 未启用时完全不加壳，出站内容与改造前一致。
package notification_setting

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

// EmailShellOptionKey 是邮件全局外壳的 options 键。
const EmailShellOptionKey = "notify.email_shell"

const (
	maxShellPartRunes = 2000
	defaultShellColor = "#2563eb"
)

var shellColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// EmailShell 是站点的邮件外壳配置。Header/Footer 允许少量内联标签（同正文白名单）。
type EmailShell struct {
	Enabled bool   `json:"enabled"`
	Accent  string `json:"accent,omitempty"`
	Header  string `json:"header,omitempty"`
	Footer  string `json:"footer,omitempty"`
}

var (
	shellMu    sync.RWMutex
	emailShell EmailShell
)

func init() {
	// common 不能反向依赖设置包，这里把外壳回调挂进去，SendEmail 单入口统一套壳。
	common.SetEmailShellApplier(ApplyEmailShell)
}

// ParseEmailShell 解析并校验外壳配置（保存前先挡坏配置）。
func ParseEmailShell(value string) (EmailShell, error) {
	var shell EmailShell
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return shell, nil
	}
	if err := json.Unmarshal([]byte(value), &shell); err != nil {
		return EmailShell{}, fmt.Errorf("邮件外壳配置不是合法 JSON：%v", err)
	}
	if err := ValidateEmailShell(shell); err != nil {
		return EmailShell{}, err
	}
	return shell, nil
}

// ValidateEmailShell 校验配色、长度与标签白名单。
func ValidateEmailShell(shell EmailShell) error {
	accent := strings.TrimSpace(shell.Accent)
	if accent != "" && !shellColorPattern.MatchString(accent) {
		return fmt.Errorf("主色必须是 #RRGGBB 形式的颜色")
	}
	for label, part := range map[string]string{"页头": shell.Header, "页脚": shell.Footer} {
		if runes := []rune(strings.TrimSpace(part)); len(runes) > maxShellPartRunes {
			return fmt.Errorf("%s不能超过 %d 个字符", label, maxShellPartRunes)
		}
		if err := validateHTML(part); err != nil {
			return fmt.Errorf("%s：%v", label, err)
		}
	}
	return nil
}

// SetEmailShellFromJSONString 解析并替换当前外壳（options 加载与保存共用）。
func SetEmailShellFromJSONString(value string) error {
	parsed, err := ParseEmailShell(value)
	if err != nil {
		return err
	}
	shellMu.Lock()
	emailShell = parsed
	shellMu.Unlock()
	return nil
}

// EmailShellSnapshot 返回当前外壳配置副本。
func EmailShellSnapshot() EmailShell {
	shellMu.RLock()
	defer shellMu.RUnlock()
	return emailShell
}

// EncodeEmailShell 序列化外壳配置。
func EncodeEmailShell(shell EmailShell) (string, error) {
	if err := ValidateEmailShell(shell); err != nil {
		return "", err
	}
	shell.Accent = strings.TrimSpace(shell.Accent)
	shell.Header = strings.TrimSpace(shell.Header)
	shell.Footer = strings.TrimSpace(shell.Footer)
	raw, err := json.Marshal(shell)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ApplyEmailShell 把正文包进站点外壳；未启用或正文为空时原样返回。
func ApplyEmailShell(content string) string {
	shell := EmailShellSnapshot()
	if !shell.Enabled || strings.TrimSpace(content) == "" {
		return content
	}
	accent := strings.TrimSpace(shell.Accent)
	if accent == "" {
		accent = defaultShellColor
	}
	header := strings.TrimSpace(shell.Header)
	if header == "" {
		header = `<div style="font-size:17px;font-weight:600;color:#111827">` + html.EscapeString(common.SystemName) + `</div>`
	}
	footer := strings.TrimSpace(shell.Footer)
	if footer == "" {
		footer = "本邮件由 " + html.EscapeString(common.SystemName) + " 自动发送，请勿直接回复。"
	}
	return `<div style="margin:0;padding:24px 12px;background:#f4f5f7;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Arial,sans-serif">` +
		`<div style="max-width:560px;margin:0 auto;background:#ffffff;border:1px solid #e5e7eb;border-radius:12px;overflow:hidden">` +
		`<div style="height:4px;background:` + accent + `"></div>` +
		`<div style="padding:20px 24px 0 24px">` + header + `</div>` +
		`<div style="padding:12px 24px 24px 24px;color:#111827;font-size:14px;line-height:1.7">` + content + `</div>` +
		`<div style="padding:14px 24px;border-top:1px solid #f0f1f3;color:#6b7280;font-size:12px;line-height:1.6">` + footer + `</div>` +
		`</div></div>`
}
