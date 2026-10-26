// @muw-owned
package service

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 设置页填的优先，主题自带的只做兜底，两者都没有时留空给调用方兜底。
func TestResolveSiteBrandingPrecedence(t *testing.T) {
	previousLogo, previousMap := common.Logo, common.OptionMap
	t.Cleanup(func() {
		common.Logo = previousLogo
		common.OptionMap = previousMap
	})

	common.OptionMap = map[string]string{
		themeLogoOptionKey:        "/uploads/theme/t/logo.png",
		themeShareImageOptionKey:  "/uploads/theme/t/share.png",
		themeDescriptionOptionKey: "主题带的描述",
	}
	common.Logo = ""
	logo, shareImage, description := ResolveSiteBranding()
	assert.Equal(t, "/uploads/theme/t/logo.png", logo, "站点没填时用主题的图标")
	assert.Equal(t, "/uploads/theme/t/share.png", shareImage)
	assert.Equal(t, "主题带的描述", description)

	// 站点自己填了就压过主题，三项各自独立判定。
	common.Logo = "https://cdn.example.com/logo.png"
	common.OptionMap["SiteDescription"] = "站点自己的描述"
	logo, shareImage, description = ResolveSiteBranding()
	assert.Equal(t, "https://cdn.example.com/logo.png", logo)
	assert.Equal(t, "/uploads/theme/t/share.png", shareImage, "分享图没填，仍走主题兜底")
	assert.Equal(t, "站点自己的描述", description)
	assert.Equal(t, "https://cdn.example.com/logo.png", SiteLogo())
}

// 首页元信息块整块重写：只留一份标题，相对路径补成绝对地址，块标记保留。
func TestInjectIndexMetaRewritesBlock(t *testing.T) {
	previousName, previousLogo, previousMap := common.SystemName, common.Logo, common.OptionMap
	previousAddress := system_setting.ServerAddress
	t.Cleanup(func() {
		common.SystemName, common.Logo, common.OptionMap = previousName, previousLogo, previousMap
		system_setting.ServerAddress = previousAddress
	})

	common.SystemName = "示例站点"
	common.Logo = ""
	common.OptionMap = map[string]string{
		themeLogoOptionKey:        "/uploads/theme/t/logo.png",
		themeShareImageOptionKey:  "/uploads/theme/t/share.png",
		themeDescriptionOptionKey: "主题带的描述",
	}
	system_setting.ServerAddress = ""

	page := "<head>\n" +
		"    <!--muw:meta:start-->\n" +
		"    <title>旧标题</title>\n" +
		"    <!--muw:meta:end-->\n" +
		"  </head>"
	out := string(InjectIndexMeta([]byte(page), "https://example.com", "/about"))

	assert.NotContains(t, out, "旧标题")
	assert.Contains(t, out, "<title>示例站点</title>")
	assert.Equal(t, 1, strings.Count(out, "<title>"), "整块替换，不能留下两份标题")
	assert.Contains(t, out, `href="https://example.com/uploads/theme/t/logo.png"`, "主题的相对路径要补成绝对地址")
	assert.Contains(t, out, `content="https://example.com/uploads/theme/t/share.png"`)
	assert.Contains(t, out, `content="https://example.com/about"`, "og:url 用请求路径")
	assert.Contains(t, out, "主题带的描述")
	assert.Contains(t, out, "<!--muw:meta:start-->")
	assert.Contains(t, out, "<!--muw:meta:end-->")

	// 配了 Server Address 时以它为准，忽略请求来源；主题也没有图标时回落到 /logo.png。
	common.OptionMap = map[string]string{}
	system_setting.ServerAddress = "https://site.example.net/"
	out = string(InjectIndexMeta([]byte(page), "http://10.0.0.1", "/"))
	assert.Contains(t, out, `href="https://site.example.net/logo.png"`, "两处都没有时回落到 /logo.png")
	assert.Contains(t, out, `content="https://site.example.net/og.png"`)
	assert.Contains(t, out, `content="https://site.example.net/"`, "og:url 用 Server Address")

	// 没有标记时原样返回，不猜结构。
	plain := []byte("<head><title>plain</title></head>")
	require.Equal(t, string(plain), string(InjectIndexMeta(plain, "https://example.com", "/")))
}
