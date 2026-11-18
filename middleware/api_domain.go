// @muw-owned
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// apiDomainNotFoundPage 是 API 域专用的 404 页面。
//
// 这里刻意做成一份自包含的静态 HTML：不引脚本、不带任何跳转链接，只是一个说明——浏览器的
// Accept 是 text/html，而 API 客户端发的是 JSON 语义，后者仍拿 JSON。
const apiDomainNotFoundPage = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>404</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
    padding: 24px; background: #f6f6f7; color: #1b1b1f;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
  }
  main { width: 100%; max-width: 460px; }
  .code { font-size: 64px; font-weight: 700; letter-spacing: -2px; line-height: 1; margin: 0 0 12px; color: #8a8a94; }
  h1 { font-size: 18px; margin: 0 0 8px; font-weight: 600; }
  p { margin: 0 0 10px; font-size: 14px; line-height: 1.65; color: #5b5b66; }
  code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; }
  .paths { margin: 16px 0 0; padding: 12px 14px; border: 1px solid #e3e3e8; border-radius: 10px; background: #fff; }
  .paths p { margin: 0; }
  @media (prefers-color-scheme: dark) {
    body { background: #141416; color: #ececf1; }
    p { color: #a0a0ab; }
    .code { color: #6f6f7a; }
    .paths { border-color: #2a2a30; background: #1c1c20; }
  }
</style>
</head>
<body>
<main>
  <p class="code">404</p>
  <h1>这个地址不提供网页</h1>
  <p>这是一台 API 专用域名，只承载模型调用。</p>
  <div class="paths">
    <p>可用的调用入口：<code>/v1</code> · <code>/v1beta</code> · <code>/mj</code></p>
  </div>
  <p>浏览器在这里没有可看的内容。</p>
</main>
</body>
</html>
`

// apiDomainNotFound 返回 API 域的 404：浏览器拿静态页面，API 客户端仍拿 JSON。
func apiDomainNotFound(c *gin.Context) {
	accept := strings.ToLower(c.GetHeader("Accept"))
	if strings.Contains(accept, "text/html") {
		c.Data(http.StatusNotFound, "text/html; charset=utf-8", []byte(apiDomainNotFoundPage))
		c.Abort()
		return
	}
	c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
		"success": false,
		"message": "not found",
	})
}

// ApiDomainBindingGuard 校验请求域与密钥归属是否同一个用户。
//
// 开启后每个用户拿到 <label>.<ApiDomain>，只有该用户的密钥能在这个域上调用；
// 密钥本身对了、域不对同样拒绝，密钥泄露后单靠 key 无法直接使用。
//
// 返回 false 表示已经写过响应，调用方直接 return。
func ApiDomainBindingGuard(c *gin.Context, userId int) bool {
	label, matched := common.SplitApiDomainHost(c.Request.Host)
	if !matched {
		// 不是专属域体系里的 Host：按原有规则处理。
		return true
	}
	if label == "" {
		// 公共根域：未强制时保留兼容入口。
		if common.ApiDomainEnforce {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"code":    "API_DOMAIN_REQUIRED",
				"message": "请使用账号的专属 API 地址访问",
			})
			return false
		}
		return true
	}
	ownerId, err := model.GetUserIdByApiLabel(label)
	if err != nil {
		status := http.StatusInternalServerError
		code := "API_DOMAIN_LOOKUP_FAILED"
		message := "专属域名校验失败"
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 未分配的标签一律 404：不暴露标签不存在与未分配的区别。
			status = http.StatusNotFound
			code = "API_DOMAIN_NOT_FOUND"
			message = "not found"
		}
		c.AbortWithStatusJSON(status, gin.H{"success": false, "code": code, "message": message})
		return false
	}
	if ownerId != userId {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success": false,
			"code":    "API_DOMAIN_MISMATCH",
			"message": "该 API 地址与当前密钥不属于同一账号",
		})
		return false
	}
	c.Set("api_domain_label", strings.ToLower(label))
	return true
}

// ApiDomainHostGuard 只允许「配置过的 API 母域」提供模型调用入口。
//
// 未配置 ApiDomains（功能未启用）时完全放行。一旦配置，面板域名、裸 IP、以及任何
// 指向源站的其它域名都不再提供 /v1、/v1beta、/mj、任务与插件等模型接口：想调用只能
// 走 API 母域。母域本身是否放行由 ApiDomainEnforce 决定，子域还要求密钥与账号同属。
func ApiDomainHostGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(common.ApiDomains) == 0 {
			c.Next()
			return
		}
		if _, matched := common.SplitApiDomainHost(c.Request.Host); !matched {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"success": false,
				"code":    "API_DOMAIN_REQUIRED",
				"message": "请使用站点提供的 API 地址访问，面板域名不提供模型接口",
			})
			return
		}
		c.Next()
	}
}

// relayPathPrefixes 是专属于 API 域的路径前缀：只有这些路径由 API 域承载。
//
// /v1、/v1beta、/mj 覆盖 OpenAI、Gemini、Midjourney 三类入口；/:mode/mj 这种带模式段
// 的写法另算（见 isRelayPath）。
var relayPathPrefixes = []string{"/v1", "/v1beta", "/mj"}

// isRelayPath 判断路径是否属于模型调用接口。
func isRelayPath(path string) bool {
	for _, prefix := range relayPathPrefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	// 形如 /fast/mj/submit/imagine 的模式段写法：第二段是 mj 即视为调用入口。
	rest := strings.TrimPrefix(path, "/")
	if i := strings.IndexByte(rest, '/'); i > 0 {
		tail := rest[i:]
		return tail == "/mj" || strings.HasPrefix(tail, "/mj/")
	}
	return false
}

// ApiDomainRelayPathGuard API 域（母域与各账号子域）只承载模型调用。
//
// 面板页面、静态资源、面板接口（/api）、调试台（/pg）、OIDC 等一律 404：API 域出现在
// 用户眼前时只应该是一个 API 入口，从它打开面板会绕开「面板域名」这层认知，也让分域
// 之后的地址归属变得含糊。面板域名与裸 IP 不受影响：它们由 ApiDomainHostGuard 拦掉
// 模型接口，其余路径照常服务。
//
// 按路径判断而不是看 Accept 头 —— 头部可以随便伪造，漏拦就等于面板照开。
func ApiDomainRelayPathGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(common.ApiDomains) == 0 {
			c.Next()
			return
		}
		if _, matched := common.SplitApiDomainHost(c.Request.Host); !matched {
			c.Next()
			return
		}
		if isRelayPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		apiDomainNotFound(c)
	}
}

// ApiDomainNotARelayRoute 挂在 NoRoute 链上（插件分发器之后）：API 域（母域与子域）没有命中
// 任何已注册路由时一律 404，面板 HTML、静态资源、未知路径都不会从这些域名吐出去。
func ApiDomainNotARelayRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, matched := common.SplitApiDomainHost(c.Request.Host); !matched {
			c.Next()
			return
		}
		apiDomainNotFound(c)
	}
}
