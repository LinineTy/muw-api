// @muw-owned
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupApiDomainGuardTest 准备只有 users 表的内存库，并设定母域配置。
func setupApiDomainGuardTest(t *testing.T, domains []string, enforce bool) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	previousType := common.MainDatabaseType()
	previousDomains := common.ApiDomains
	previousEnforce := common.ApiDomainEnforce
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.ApiDomains = domains
	common.ApiDomainEnforce = enforce
	t.Cleanup(func() {
		model.DB = previousDB
		common.SetMainDatabaseType(previousType)
		common.ApiDomains = previousDomains
		common.ApiDomainEnforce = previousEnforce
	})
	return db
}

func newTestRouteEngine(guards ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	for _, guard := range guards {
		engine.Use(guard)
	}
	engine.GET("/api/status", func(c *gin.Context) { c.String(http.StatusOK, "panel") })
	return engine
}

// relayRouteEngine 只在模型入口上挂守卫，与生产一致（守卫挂在 relay 路由组上，不是全局）。
func relayRouteEngine(guard gin.HandlerFunc) *gin.Engine {
	engine := newTestRouteEngine()
	engine.GET("/v1/models", guard, func(c *gin.Context) { c.String(http.StatusOK, "relay") })
	return engine
}

func guardRequest(engine *gin.Engine, host string, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Host = host
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

// 口径：配了 API 母域之后，只有母域与 <label>.<母域> 提供模型接口；
// 面板域名、裸 IP、其它指向源站的域名一律拒绝。
func TestApiDomainHostGuard(t *testing.T) {
	// 功能未启用：任何域名照旧能调模型接口。
	setupApiDomainGuardTest(t, nil, false)
	assert.Equal(t, http.StatusOK, guardRequest(relayRouteEngine(ApiDomainHostGuard()), "panel.example.com", "/v1/models").Code)

	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := relayRouteEngine(ApiDomainHostGuard())
	cases := []struct {
		host string
		code int
	}{
		{"api.example.com", http.StatusOK},
		{"api.example.com.", http.StatusOK},
		{"abcdefgh.api.example.com", http.StatusOK},
		{"abcdefgh.api.example.com:8443", http.StatusOK},
		{"panel.example.com", http.StatusForbidden},
		{"192.0.2.147", http.StatusForbidden},
		{"api.example.com.evil.test", http.StatusForbidden},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.code, guardRequest(engine, tc.host, "/v1/models").Code, tc.host)
	}
	// 面板接口不归这条守卫管（面板域名照常提供 dashboard）。
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/api/status").Code)
	// 功能关掉后又恢复放行。
	common.ApiDomains = nil
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/v1/models").Code)
}

func TestApiDomainBindingGuardMatchesKeyOwner(t *testing.T) {
	db := setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	require.NoError(t, db.Create(&model.User{Id: 7, Username: "domain-owner", AffCode: "aff7", ApiLabel: "abcdefgh"}).Error)
	require.NoError(t, db.Create(&model.User{Id: 8, Username: "domain-other", AffCode: "aff8", ApiLabel: "ijklmnop"}).Error)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if ApiDomainBindingGuard(c, 7) {
			c.String(http.StatusOK, "ok")
		}
	})

	assert.Equal(t, http.StatusOK, guardRequest(engine, "abcdefgh.api.example.com", "/v1/models").Code)
	// 同一把密钥换到别人的域上：拒绝，泄露的 key 不能借道别人的地址。
	assert.Equal(t, http.StatusForbidden, guardRequest(engine, "ijklmnop.api.example.com", "/v1/models").Code)
	// 没分配的标签一律 404：不区分「不存在」与「未分配」。
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "zzzzzzzz.api.example.com", "/v1/models").Code)
	// 不属于专属域体系的 Host：这里放行，由 ApiDomainHostGuard 决定去留。
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/v1/models").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "api.example.com", "/v1/models").Code)

	// 开启强制后母域本身不再接受调用，必须用账号自己的地址。
	common.ApiDomainEnforce = true
	assert.Equal(t, http.StatusForbidden, guardRequest(engine, "api.example.com", "/v1/models").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "abcdefgh.api.example.com", "/v1/models").Code)
}

// 专属子域不提供面板接口：这条守卫在生产里是全局挂载的，所以测试也全局挂。
func TestApiDomainReservedPathGuard(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := newTestRouteEngine(ApiDomainReservedPathGuard())
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "abcdefgh.api.example.com", "/api/status").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "api.example.com", "/api/status").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/api/status").Code)
}

func TestApiDomainNotARelayRoute(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := gin.New()
	engine.NoRoute(ApiDomainNotARelayRoute(), func(c *gin.Context) { c.String(http.StatusOK, "web") })
	// 专属子域上没有命中的路由一律 404：面板 HTML 与静态资源不外露。
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "abcdefgh.api.example.com", "/dashboard").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/dashboard").Code)
}
