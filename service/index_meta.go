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

// 主题自带的品牌三项存在这三个 option 键里（选中主题时由 controller 写入），
// 只作为兜底：站点自己在设置页填的值优先。
const (
	themeLogoOptionKey        = "HomePageThemeLogo"
	themeShareImageOptionKey  = "HomePageThemeShareImage"
	themeDescriptionOptionKey = "HomePageThemeDescription"
)

// ResolveSiteBranding 返回当前实际生效的品牌三项：设置页填的优先，主题自带的兜底；
// 两者都没有时返回空串，由调用方决定默认值。
func ResolveSiteBranding() (logo, shareImage, description string) {
	pick := func(site, themed string) string {
		if value := strings.TrimSpace(site); value != "" {
			return value
		}
		return strings.TrimSpace(themed)
	}
	return pick(common.Logo, common.OptionMap[themeLogoOptionKey]),
		pick(common.OptionMap["ShareImage"], common.OptionMap[themeShareImageOptionKey]),
		pick(common.OptionMap["SiteDescription"], common.OptionMap[themeDescriptionOptionKey])
}

// SiteLogo 只取图标那一项，供 /api/status 使用。
func SiteLogo() string {
	logo, _, _ := ResolveSiteBranding()
	return logo
}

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
	logo, shareImage, description := ResolveSiteBranding()
	if description == "" {
		description = defaultIndexDescription
	}
	logo = absoluteAssetURL(origin, logo, defaultIndexLogo)
	share := absoluteAssetURL(origin, shareImage, defaultIndexShareImage)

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
