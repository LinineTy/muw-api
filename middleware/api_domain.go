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

// ApiDomainPanelGuard 专属子域只承载模型调用：浏览器直接打开（Accept 含 text/html）一律 404，
// 避免同一套面板在多个域名上各开一份入口。API 客户端请求（JSON）不受影响。
func ApiDomainPanelGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		label, matched := common.SplitApiDomainHost(c.Request.Host)
		if !matched || label == "" {
			c.Next()
			return
		}
		if c.Request.Method == http.MethodGet && strings.Contains(c.GetHeader("Accept"), "text/html") {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "not found",
			})
			return
		}
		c.Next()
	}
}
