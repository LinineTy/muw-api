// @muw-owned
// 邮件全局外壳：所有出站邮件共用的版式（主色、页头、页脚）。
//
// 单条通知的正文仍由各自的模板决定（见 notification_setting.Override），
// 外壳只负责「同一套版式」：换站点名、换配色、加签名，都不必再动每一条模板。
// 默认启用一套设计好的版式——验证码一类的基础邮件本来就该像样，管理员也可以关掉，
// 关掉后出站内容与改造前完全一致。
package notification_setting

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
)

// EmailShellOptionKey 是邮件全局外壳的 options 键。
const EmailShellOptionKey = "notify.email_shell"

const (
	maxShellPartRunes = 2000
	defaultShellColor = "#2563eb"
	shellFontStack    = "-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,sans-serif"
)

var shellColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// 正文里出现这些标签就按 HTML 处理，不再做换行转换。
var shellHTMLTagPattern = regexp.MustCompile(`(?i)<(p|div|br|ul|ol|li|h[1-6]|table|tr|td|blockquote|pre)\b`)
var shellLinkTagPattern = regexp.MustCompile(`(?i)<a\s`)
var shellURLPattern = regexp.MustCompile(`https?://[^\s<>"']+`)
var shellLinkStyledPattern = regexp.MustCompile(`(?i)<a\s+[^>]*style=`)

// EmailShell 是站点的邮件外壳配置。Header/Footer 允许少量内联标签（同正文白名单）。
type EmailShell struct {
	Enabled bool   `json:"enabled"`
	Accent  string `json:"accent,omitempty"`
	// LogoURL 是页头左上角的站点 Logo（外链图片，建议 2x 高度 56px）。
	LogoURL string `json:"logo_url,omitempty"`
	Header  string `json:"header,omitempty"`
	Footer  string `json:"footer,omitempty"`
}

var (
	shellMu    sync.RWMutex
	emailShell = EmailShell{Enabled: true}
)

func init() {
	// common 不能反向依赖设置包，这里把外壳回调挂进去，SendEmail 单入口统一套壳。
	common.SetEmailShellApplier(ApplyEmailShell)
}

// defaultEmailShell 是没有任何配置时的形态：开着，用内置配色与默认页头页脚。
func defaultEmailShell() EmailShell {
	return EmailShell{Enabled: true}
}

// ParseEmailShell 解析并校验外壳配置（保存前先挡坏配置）。
// 空值 = 从未配置过 ⇒ 回到默认版式（启用），而不是静默关掉。
func ParseEmailShell(value string) (EmailShell, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return defaultEmailShell(), nil
	}
	var shell EmailShell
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
	if logo := strings.TrimSpace(shell.LogoURL); logo != "" {
		if utf8.RuneCountInString(logo) > 500 {
			return fmt.Errorf("Logo 地址不能超过 500 个字符")
		}
		parsed, err := url.Parse(logo)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("Logo 必须是 http(s) 图片地址")
		}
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
	out := emailShell
	if strings.TrimSpace(out.Accent) == "" {
		out.Accent = defaultShellColor
	}
	return out
}

// EncodeEmailShell 序列化外壳配置。
func EncodeEmailShell(shell EmailShell) (string, error) {
	if err := ValidateEmailShell(shell); err != nil {
		return "", err
	}
	shell.Accent = strings.TrimSpace(shell.Accent)
	shell.LogoURL = strings.TrimSpace(shell.LogoURL)
	shell.Header = strings.TrimSpace(shell.Header)
	shell.Footer = strings.TrimSpace(shell.Footer)
	raw, err := json.Marshal(shell)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ApplyEmailShell 把正文包进站点外壳；未启用或正文为空时原样返回。
// subject 作为版式里的标题渲染（正文本身通常不含标题），custom header 为空时省略页头。
func ApplyEmailShell(subject string, content string) string {
	shell := EmailShellSnapshot()
	if !shell.Enabled || strings.TrimSpace(content) == "" {
		return content
	}
	accent := shell.Accent
	if !shellColorPattern.MatchString(accent) {
		accent = defaultShellColor
	}
	footer := strings.TrimSpace(shell.Footer)
	if footer == "" {
		footer = "本邮件由 " + html.EscapeString(common.SystemName) + " 自动发送，请勿直接回复。"
	}
	body := linkifyEmailBody(content, accent)

	headerRow := ""
	if header := strings.TrimSpace(shell.Header); header != "" || strings.TrimSpace(shell.LogoURL) != "" {
		logoHTML := ""
		if logo := strings.TrimSpace(shell.LogoURL); logo != "" {
			logoHTML = `<img src="` + html.EscapeString(logo) +
				`" alt="" height="28" style="display:block;border:0;height:28px;width:auto;margin:0 0 10px 0">`
		}
		textHTML := ""
		if header != "" {
			textHTML = `<div style="font-family:` + shellFontStack +
				`;font-size:13px;line-height:1.5;color:#6b7280">` + header + `</div>`
		}
		headerRow = `<tr><td style="padding:24px 26px 0 26px">` + logoHTML + textHTML + `</td></tr>`
	}
	titleRow := ""
	if title := strings.TrimSpace(subject); title != "" {
		titlePad := "22px"
		if headerRow != "" {
			titlePad = "10px"
		}
		titleRow = `<tr><td style="padding:` + titlePad +
			` 26px 4px;font-family:` + shellFontStack +
			`;font-size:18px;font-weight:600;line-height:1.4;letter-spacing:-0.01em;color:#0f172a">` +
			html.EscapeString(title) + `</td></tr>`
	}
	if headerRow == "" && titleRow == "" {
		headerRow = `<tr><td style="height:22px;line-height:22px;font-size:0">&nbsp;</td></tr>`
	}

	// 版式用 table 写：Outlook / 老版 Gmail 对 flex 与 max-width 的支持并不可靠。
	return `<div style="margin:0;padding:0;background:#f4f5f7">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f4f5f7">` +
		`<tr><td align="center" style="padding:28px 12px">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" ` +
		`style="max-width:560px;width:100%;background:#ffffff;border:1px solid #e8eaee;border-radius:16px;overflow:hidden">` +
		`<tr><td height="4" style="height:4px;line-height:4px;font-size:0;background:` + accent + `">&nbsp;</td></tr>` +
		headerRow + titleRow +
		`<tr><td style="padding:8px 26px 26px 26px;font-family:` + shellFontStack +
		`;font-size:15px;line-height:1.75;color:#1f2937">` + body + `</td></tr>` +
		`<tr><td style="padding:16px 26px;border-top:1px solid #eef0f3;font-family:` + shellFontStack +
		`;font-size:12px;line-height:1.65;color:#6b7280">` + footer + `</td></tr>` +
		`</table>` +
		`</td></tr></table></div>`
}

// linkifyPlainText 把纯文本里的裸链变成可点的链接并着色；
// 末尾的标点（句号、逗号、中文标点）留在链接外面。
func linkifyPlainText(text string, accent string) string {
	return shellURLPattern.ReplaceAllStringFunc(text, func(match string) string {
		url := strings.TrimRight(match, ".,;:!?，。；：！？")
		suffix := strings.TrimPrefix(match, url)
		return `<a href="` + url + `" style="color:` + accent + `;text-decoration:underline">` + url + `</a>` + suffix
	})
}

// linkifyEmailBody 统一正文形态：
//   - 纯文本正文（通知类大都是）按空行分段、单换行转 <br>，避免整段挤成一行；
//   - 已经是 HTML 的正文原样保留；
//   - 正文里的链接补上站点主色，邮件客户端不会继承外层颜色。
func linkifyEmailBody(content string, accent string) string {
	if !shellHTMLTagPattern.MatchString(content) {
		paragraphs := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n\n")
		parts := make([]string, 0, len(paragraphs))
		for _, paragraph := range paragraphs {
			paragraph = strings.TrimSpace(paragraph)
			if paragraph == "" {
				continue
			}
			escaped := linkifyPlainText(html.EscapeString(paragraph), accent)
			escaped = strings.ReplaceAll(escaped, "\n", "<br>")
			parts = append(parts, `<p style="margin:0 0 14px 0">`+escaped+`</p>`)
		}
		if len(parts) == 0 {
			return content
		}
		content = strings.Join(parts, "")
	}

	if !shellLinkTagPattern.MatchString(content) {
		return content
	}
	// 已经有 style 的 a 标签不重复注入
	if shellLinkStyledPattern.MatchString(content) {
		return content
	}
	return shellLinkTagPattern.ReplaceAllString(content, `<a style="color:`+accent+`;text-decoration:underline" `)
}
