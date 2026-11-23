// @muw-owned
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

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

// 风控「本站套娃」：回环 Host + 内部分析 token 必须放行，否则配了 API 母域后
// 标记词分析全部 403（生产实测 marker analysis http 403: API_DOMAIN_REQUIRED）。
func TestApiDomainHostGuardExemptsInternalRelay(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, true)
	setting := operation_setting.GetCreditScoreSetting()
	previous := *setting
	t.Cleanup(func() { *setting = previous })
	setting.MarkerAnalysisInternalToken = "internal-relay-token"

	engine := relayRouteEngine(ApiDomainHostGuard())
	request := func(host, auth string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		req.Host = host
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		return recorder.Code
	}

	assert.Equal(t, http.StatusOK, request("127.0.0.1:3000", "Bearer internal-relay-token"), "回环 Host")
	assert.Equal(t, http.StatusOK, request("[::1]:3000", "Bearer internal-relay-token"), "回环 IPv6 Host")
	assert.Equal(t, http.StatusOK, request("panel.example.com", "Bearer internal-relay-token"), "内部 token 不看域（来源 IP 由 TokenAuth 兜底）")
	assert.Equal(t, http.StatusForbidden, request("127.0.0.1:3000", "Bearer other-token"), "token 不对照旧拒绝")
	assert.Equal(t, http.StatusForbidden, request("127.0.0.1:3000", ""), "没带 token 照旧拒绝")

	// 没有配置内部 token 时不放行：功能没开就不存在这条例外。
	setting.MarkerAnalysisInternalToken = ""
	assert.Equal(t, http.StatusForbidden, request("127.0.0.1:3000", "Bearer internal-relay-token"))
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

// API 域（母域与子域）只承载模型调用：这条守卫在生产里是全局挂载的，所以测试也全局挂。
func TestApiDomainRelayPathGuard(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := newTestRouteEngine(ApiDomainRelayPathGuard())
	engine.GET("/", func(c *gin.Context) { c.String(http.StatusOK, "panel") })
	engine.GET("/assets/index.js", func(c *gin.Context) { c.String(http.StatusOK, "panel") })
	for _, path := range []string{
		"/v1/chat/completions",
		"/v1beta/models",
		"/mj/submit/imagine",
		"/fast/mj/submit/imagine",
	} {
		engine.GET(path, func(c *gin.Context) { c.String(http.StatusOK, "relay") })
	}

	// 母域也不是面板入口：页面、静态资源、面板接口全部 404。
	for _, path := range []string{"/api/status", "/assets/index.js"} {
		assert.Equal(t, http.StatusNotFound, guardRequest(engine, "api.example.com", path).Code, path)
	}
	// 子域同样不给面板接口。
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "abcdefgh.api.example.com", "/api/status").Code)

	// 调用入口在母域与子域都放行（子域还要求密钥归属，那是另一条守卫的事）。
	for _, host := range []string{"api.example.com", "abcdefgh.api.example.com"} {
		assert.Equal(t, http.StatusOK, guardRequest(engine, host, "/v1/chat/completions").Code, host)
		assert.Equal(t, http.StatusOK, guardRequest(engine, host, "/v1beta/models").Code, host)
		assert.Equal(t, http.StatusOK, guardRequest(engine, host, "/mj/submit/imagine").Code, host)
		assert.Equal(t, http.StatusOK, guardRequest(engine, host, "/fast/mj/submit/imagine").Code, host)
	}

	// 没有匹配的 Host、面板域名照旧拿得到面板接口。
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/api/status").Code)
}

func TestIsRelayPath(t *testing.T) {
	for _, path := range []string{"/v1", "/v1/models", "/v1beta/models", "/mj/submit/imagine", "/fast/mj/submit/imagine"} {
		assert.True(t, isRelayPath(path), path)
	}
	for _, path := range []string{"/", "/assets/index.js", "/api/status", "/pg/chat/completions", "/oauth/authorize", "/v2/models"} {
		assert.False(t, isRelayPath(path), path)
	}
}

func TestApiDomainNotARelayRoute(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := gin.New()
	engine.NoRoute(ApiDomainNotARelayRoute(), func(c *gin.Context) { c.String(http.StatusOK, "web") })
	// API 域（母域与子域）上没有命中的路由一律 404：面板 HTML 与静态资源不外露。
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "abcdefgh.api.example.com", "/dashboard").Code)
	assert.Equal(t, http.StatusNotFound, guardRequest(engine, "api.example.com", "/dashboard").Code)
	assert.Equal(t, http.StatusOK, guardRequest(engine, "panel.example.com", "/dashboard").Code)
}

// 404 的形态跟着请求方走：浏览器拿一份静态页面说清原因，SDK 仍拿 JSON。
func TestApiDomainNotFoundContentNegotiation(t *testing.T) {
	setupApiDomainGuardTest(t, []string{"api.example.com"}, false)
	engine := gin.New()
	engine.Use(ApiDomainRelayPathGuard())
	engine.GET("/dashboard", func(c *gin.Context) { c.String(http.StatusOK, "should not reach") })

	request := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	request.Host = "api.example.com"
	request.Header.Set("Accept", "text/html,application/xhtml+xml")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusNotFound, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Content-Type"), "text/html")
	body := recorder.Body.String()
	assert.Contains(t, body, "404")
	// 页面不透露站点性质：连 /v1 这类入口都不写，扫到也看不出是什么站。
	assert.NotContains(t, body, "/v1")
	assert.NotContains(t, body, "API")
	assert.NotContains(t, body, "模型")
	// 页面里不放任何跳转链接，也不出现站点/面板地址：API 域不替面板做任何宣传。
	assert.NotContains(t, body, "<a ")
	assert.NotContains(t, body, "http://")
	assert.NotContains(t, body, "https://")
	assert.NotContains(t, body, "面板")
	assert.NotContains(t, body, "控制台")

	json := guardRequest(engine, "api.example.com", "/dashboard")
	assert.Equal(t, http.StatusNotFound, json.Code)
	assert.Contains(t, json.Header().Get("Content-Type"), "application/json")
	assert.Contains(t, json.Body.String(), "not found")
}
