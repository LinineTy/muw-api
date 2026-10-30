// @muw-owned
// 系统邮件的站点级覆盖渲染。
//
// 验证码、密码重置、邮箱绑定、安全提醒这四封信原先写死在代码里，管理员只能看
// 不能改。放开编辑后这里负责把站点模板渲染成最终正文；没配覆盖（或某个字段留空）
// 时返回空串，调用方沿用内置的多语言文案，存量行为一个字节都不变。
package notification_setting

import (
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

var systemPlaceholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)

// SystemOverride 渲染系统邮件的站点覆盖。空串表示该字段没有覆盖，用内置文案。
func SystemOverride(typ string, vars map[string]string) (subject, body string) {
	ov, ok := GetOverride(typ)
	if !ok || ov.Disabled {
		return "", ""
	}
	all := make(map[string]string, len(vars)+1)
	for key, value := range vars {
		all[key] = value
	}
	if _, exists := all["site"]; !exists {
		all["site"] = common.SystemName
	}
	if text := strings.TrimSpace(ov.Subject); text != "" {
		subject = renderSystemText(text, all)
	}
	if text := strings.TrimSpace(ov.Body); text != "" {
		body = renderSystemText(text, all)
	}
	return subject, body
}

// renderSystemText 替换 {{name}}：先按原样查，再按小写查，找不到就原样保留
// （宁可让管理员看到漏填的占位符，也不要把它们悄悄抹掉）。
func renderSystemText(tpl string, vars map[string]string) string {
	return systemPlaceholderPattern.ReplaceAllStringFunc(tpl, func(match string) string {
		sub := systemPlaceholderPattern.FindStringSubmatch(match)
		if sub == nil {
			return match
		}
		if value, ok := vars[sub[1]]; ok {
			return value
		}
		if value, ok := vars[strings.ToLower(sub[1])]; ok {
			return value
		}
		return match
	})
}

// RenderSystemBody 只渲染正文。同一类邮件有时要发多封（例如换邮箱时给旧地址
// 再发一封验证码），主题相同、占位符不同，这时只取正文即可。
func RenderSystemBody(typ string, vars map[string]string) string {
	_, body := SystemOverride(typ, vars)
	return body
}
