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

// ApiDomainReservedPathGuard 专属子域只承载模型调用：/api（面板管理接口）与 /pg（面板调试台，
// 走用户态认证）一律 404。按路径判断而不是看 Accept 头 —— 头部可以随便伪造，漏拦就等于面板照开。
func ApiDomainReservedPathGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		label, matched := common.SplitApiDomainHost(c.Request.Host)
		if !matched || label == "" {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		if path == "/api" || strings.HasPrefix(path, "/api/") || path == "/pg" || strings.HasPrefix(path, "/pg/") {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "not found",
			})
			return
		}
		c.Next()
	}
}

// ApiDomainNotARelayRoute 挂在 NoRoute 链上（插件分发器之后）：专属子域没有命中任何已注册路由时
// 一律 404，面板 HTML、静态资源、未知路径都不会从这个域名吐出去。
func ApiDomainNotARelayRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		label, matched := common.SplitApiDomainHost(c.Request.Host)
		if !matched || label == "" {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "not found",
		})
	}
}
