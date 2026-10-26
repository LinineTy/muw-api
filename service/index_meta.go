// @muw-owned
package service

import (
	"html"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// 首页元信息块：抓取器只读静态 HTML、不跑 JS，所以标题、描述、图标、分享图
// 必须在服务端吐 index.html 的时候就写好。web-next/index.html 里块内是可直接
// 使用的默认值（本地 dev 直接打开也正常），线上由这里整块重写。
const (
	indexMetaStartMarker = "<!--muw:meta:start-->"
	indexMetaEndMarker   = "<!--muw:meta:end-->"

	defaultIndexTitle       = "Muw API"
	defaultIndexDescription = "An open AI API platform that better suits personal preferences."
	defaultIndexLogo        = "/logo.png"
	defaultIndexShareImage  = "/og.png"
)

// InjectIndexMeta 用当前站点配置重写 index.html 的元信息块。
// origin 是请求来源（协议 + 主机），用于把站内相对路径变成绝对地址 ——
// 社交平台抓取 og:image 时不会补全相对路径。配了 Server Address 时以它为准。
func InjectIndexMeta(page []byte, origin, requestPath string) []byte {
	text := string(page)
	start := strings.Index(text, indexMetaStartMarker)
	if start < 0 {
		return page
	}
	rest := text[start+len(indexMetaStartMarker):]
	end := strings.Index(rest, indexMetaEndMarker)
	if end < 0 {
		return page
	}
	block := renderIndexMeta(resolveOrigin(origin), requestPath)
	out := text[:start+len(indexMetaStartMarker)] + "\n" + block + "    " + rest[end:]
	return []byte(out)
}

func resolveOrigin(fallback string) string {
	origin := strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	if origin != "" {
		return origin
	}
	return strings.TrimRight(strings.TrimSpace(fallback), "/")
}

func renderIndexMeta(origin, requestPath string) string {
	title := strings.TrimSpace(common.SystemName)
	if title == "" {
		title = defaultIndexTitle
	}
	description := strings.TrimSpace(common.OptionMap["SiteDescription"])
	if description == "" {
		description = defaultIndexDescription
	}
	logo := absoluteAssetURL(origin, common.Logo, defaultIndexLogo)
	share := absoluteAssetURL(origin, common.OptionMap["ShareImage"], defaultIndexShareImage)

	pagePath := requestPath
	if pagePath == "" {
		pagePath = "/"
	}
	pageURL := origin + pagePath
	if origin == "" {
		pageURL = pagePath
	}

	titleAttr := html.EscapeString(title)
	descriptionAttr := html.EscapeString(description)
	var b strings.Builder
	b.WriteString("    <title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title>\n")
	b.WriteString(`    <meta name="title" content="` + titleAttr + "\" />\n")
	b.WriteString(`    <meta name="description" content="` + descriptionAttr + "\" />\n")
	b.WriteString(`    <link rel="icon" href="` + html.EscapeString(logo) + "\" />\n")
	b.WriteString(`    <link rel="apple-touch-icon" href="` + html.EscapeString(logo) + "\" />\n")
	b.WriteString("    <meta property=\"og:type\" content=\"website\" />\n")
	b.WriteString(`    <meta property="og:site_name" content="` + titleAttr + "\" />\n")
	b.WriteString(`    <meta property="og:title" content="` + titleAttr + "\" />\n")
	b.WriteString(`    <meta property="og:description" content="` + descriptionAttr + "\" />\n")
	b.WriteString(`    <meta property="og:url" content="` + html.EscapeString(pageURL) + "\" />\n")
	b.WriteString(`    <meta property="og:image" content="` + html.EscapeString(share) + "\" />\n")
	b.WriteString("    <meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
	b.WriteString(`    <meta name="twitter:title" content="` + titleAttr + "\" />\n")
	b.WriteString(`    <meta name="twitter:description" content="` + descriptionAttr + "\" />\n")
	b.WriteString(`    <meta name="twitter:image" content="` + html.EscapeString(share) + "\" />\n")
	return b.String()
}

// absoluteAssetURL 把站内相对路径补成绝对地址；外链原样返回。
func absoluteAssetURL(origin, value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	if origin == "" {
		return value
	}
	return origin + value
}
