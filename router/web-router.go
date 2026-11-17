package router

import (
	"embed"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
)

// WebAssets holds the embedded dashboard frontend assets.
type WebAssets struct {
	BuildFS   embed.FS
	IndexPage []byte
}

func SetWebRouter(router *gin.Engine, assets WebAssets, pluginDispatcher gin.HandlerFunc) {
	frontendFS := common.EmbedFolder(assets.BuildFS, "web-next/dist")
	compress := gzip.Gzip(gzip.DefaultCompression)

	router.NoRoute(
		pluginDispatcher,
		// 专属子域没有命中任何已注册路由时一律 404（面板与静态资源不外露）。
		middleware.ApiDomainNotARelayRoute(),
		middleware.RouteTag("web"),
		func(c *gin.Context) {
			// ServeFrontendFiles sends build files already compressed.
			if !frontendFS.Exists("/", c.Request.URL.Path) {
				compress(c)
			}
		},
		middleware.AccessTokenAudit(),
		middleware.GlobalWebRateLimit(frontendFS),
		middleware.Cache(),
		// Serve user-uploaded files (avatars) from the filesystem before the
		// embedded frontend, which has no knowledge of runtime-uploaded assets.
		static.Serve("/uploads", static.LocalFile(common.UploadDir, false)),
		middleware.ServeFrontendFiles(frontendFS),
		func(c *gin.Context) {
			if strings.HasPrefix(c.Request.RequestURI, "/v1") || strings.HasPrefix(c.Request.RequestURI, "/api") || strings.HasPrefix(c.Request.RequestURI, "/assets") {
				controller.RelayNotFound(c)
				return
			}
			c.Header("Cache-Control", "no-cache")
			// 首页的标题/描述/图标/分享图按后台配置重写：抓取器不跑 JS，
			// 只在浏览器里改 title 对它们无效。
			c.Data(http.StatusOK, "text/html; charset=utf-8",
				service.InjectIndexMeta(assets.IndexPage, requestOrigin(c), c.Request.URL.Path))
		},
	)
}

// requestOrigin 返回请求来源（协议 + 主机），只作兜底：配了 Server Address 时
// InjectIndexMeta 会优先用它，避免反代后面拼出内网地址。
func requestOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := c.GetHeader("X-Forwarded-Proto"); proto == "https" || proto == "http" {
		scheme = proto
	}
	return scheme + "://" + c.Request.Host
}
