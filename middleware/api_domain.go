// @muw-owned
package middleware

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// apiDomainNotFoundPage 是 API 域专用的 404 页面：只有「不存在」，不透露任何业务信息。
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
  html { -webkit-text-size-adjust: 100%; }
  body {
    margin: 0; min-height: 100vh; min-height: 100dvh;
    display: flex; align-items: center; justify-content: center;
    padding: 32px 24px; background: #f7f7f8; color: #17171b;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
    text-align: center; -webkit-font-smoothing: antialiased;
  }
  main { max-width: 360px; }
  .code {
    margin: 0 0 18px; font-size: 76px; font-weight: 700; line-height: 1;
    letter-spacing: normal; font-variant-numeric: tabular-nums; color: #c2c2ca;
  }
  h1 { margin: 0 0 8px; font-size: 19px; font-weight: 600; line-height: 1.4; }
  p { margin: 0; font-size: 14px; line-height: 1.6; color: #6f6f7b; }
  @media (prefers-color-scheme: dark) {
    body { background: #101012; color: #f0f0f5; }
    .code { color: #4a4a56; }
    p { color: #8c8c98; }
  }
</style>
</head>
<body>
<main>
  <p class="code">404</p>
  <h1>页面不存在</h1>
  <p>Page not found.</p>
</main>
</body>
</html>
`

// abortApiDomainJSON 写 JSON 错误时补一份 OpenAI 风格的 error 对象。
//
// 不少客户端只读 error.message，读不到就把状态码当成「密钥无效」或「连接失败」，
// 真实原因（域不对、前缀没分配）到不了用户眼前；顶层字段保留给旧前端。
func abortApiDomainJSON(c *gin.Context, status int, code string, message string) {
	body := gin.H{
		"success": false,
		"message": message,
		"error": gin.H{
			"message": message,
			"type":    "invalid_request_error",
			"code":    code,
		},
	}
	if code != "" {
		body["code"] = code
	}
	c.AbortWithStatusJSON(status, body)
}

// apiDomainNotFound 返回 API 域的 404：浏览器拿静态页面，API 客户端仍拿 JSON。
func apiDomainNotFound(c *gin.Context) {
	accept := strings.ToLower(c.GetHeader("Accept"))
	if strings.Contains(accept, "text/html") {
		c.Data(http.StatusNotFound, "text/html; charset=utf-8", []byte(apiDomainNotFoundPage))
		c.Abort()
		return
	}
	abortApiDomainJSON(c, http.StatusNotFound, "not_found", "not found")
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
			abortApiDomainJSON(c, http.StatusForbidden, "API_DOMAIN_REQUIRED", "面板域名不提供模型接口，请在客户端填写账号的专属 API 地址（控制台「密钥」页可查看）")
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
		abortApiDomainJSON(c, status, code, message)
		return false
	}
	if ownerId != userId {
		abortApiDomainJSON(c, http.StatusForbidden, "API_DOMAIN_MISMATCH", "该 API 地址与当前密钥不属于同一账号，请换成这把密钥所属账号的地址")
		return false
	}
	c.Set("api_domain_label", strings.ToLower(label))
	return true
}

// isInternalRelayRequest 判断请求是否为风控中心的「本站套娃」内部调用。
//
// 标记词分析从 http://127.0.0.1:3000/v1 回调本站，Host 是回环地址，不在 ApiDomains
// 体系内；若不放行，配置了 API 母域后所有分析请求都会被这条守卫 403。放行依据只看
// Authorization 是否等于内部分析 token（constant-time 比较）：该 token 挂在 root 名下，
// 且 token 自身的 allow_ips 只允许 127.0.0.1/::1，外部持 token 也过不了 TokenAuth，
// 因此这里不会给域限制留缺口。
func isInternalRelayRequest(c *gin.Context) bool {
	internalToken := operation_setting.GetCreditScoreSetting().MarkerAnalysisInternalToken
	if internalToken == "" {
		return false
	}
	auth := c.GetHeader("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	presented := strings.TrimSpace(auth[len(prefix):])
	return subtle.ConstantTimeCompare([]byte(presented), []byte(internalToken)) == 1
}

// ApiDomainHostGuard 只允许「配置过的 API 母域」提供模型调用入口。
//
// 未配置 ApiDomains（功能未启用）时完全放行。一旦配置，面板域名、裸 IP、以及任何
// 指向源站的其它域名都不再提供 /v1、/v1beta、/mj、任务与插件等模型接口：想调用只能
// 走 API 母域。母域本身是否放行由 ApiDomainEnforce 决定，子域还要求密钥与账号同属。
// 风控「本站套娃」的内部调用（见 isInternalRelayRequest）是唯一例外。
func ApiDomainHostGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(common.ApiDomains) == 0 {
			c.Next()
			return
		}
		if isInternalRelayRequest(c) {
			c.Next()
			return
		}
		if _, matched := common.SplitApiDomainHost(c.Request.Host); !matched {
			abortApiDomainJSON(c, http.StatusForbidden, "API_DOMAIN_REQUIRED", "面板域名不提供模型接口，请在客户端填写账号的专属 API 地址（控制台「密钥」页可查看）")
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
