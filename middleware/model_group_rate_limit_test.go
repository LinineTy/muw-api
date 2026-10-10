// @muw-owned
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRateLimitTest(t *testing.T) *gorm.DB {
	gin.SetMode(gin.TestMode)
	forget := func() {
		// 每次测试换一套内存计数（键里带 user/组，跨测试会互相影响）
		inMemoryRateLimiter = common.InMemoryRateLimiter{}
		inMemoryRateLimiter.Init(time.Minute)
	}
	forget()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ModelGroup{}, &model.RateLimit{}))
	prev := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = prev })
	return db
}

func runRelayHit(t *testing.T, r *gin.Engine, userId int, group, mark string) int {
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("X-Test-User", mark)
	r.ServeHTTP(w, req)
	return w.Code
}

func buildEngine(userId int, group string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("id", userId)
		common.SetContextKey(c, constant.ContextKeyUsingGroup, group)
		c.Next()
	})
	r.Use(ModelGroupRateLimit())
	r.POST("/v1/chat/completions", func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

// 用户侧：QPS=1 ⇒ 同一秒第 2 条就被掐（429）。
func TestModelGroupRateLimitUserQps(t *testing.T) {
	db := setupRateLimitTest(t)
	require.NoError(t, db.Create(&model.ModelGroup{Name: "high", DisplayName: "high", Enabled: true}).Error)
	var group model.ModelGroup
	require.NoError(t, db.Where("name = ?", "high").First(&group).Error)
	require.NoError(t, db.Create(&model.RateLimit{Scope: model.RateLimitScopeUserModelGroup, UserId: 7, ModelGroupId: group.Id, Qps: 1, Enabled: true}).Error)
	require.NoError(t, model.RefreshRateLimitCache())

	require.Equal(t, 1, model.EffectiveQpsForTest(7, "high"))
	r := buildEngine(7, "high")

	require.Equal(t, http.StatusOK, runRelayHit(t, r, 7, "high", "a"))
	require.Equal(t, http.StatusTooManyRequests, runRelayHit(t, r, 7, "high", "b"))

	// 别的用户不受影响（用户侧各自计数）
	other := buildEngine(8, "high")
	require.Equal(t, http.StatusOK, runRelayHit(t, other, 8, "high", "c"))
}

// 渠道侧：全站共享一个桶 —— 换个用户打同一个渠道的同一个模型，照样掐。
func TestChannelModelBucketIsSharedAcrossUsers(t *testing.T) {
	db := setupRateLimitTest(t)
	require.NoError(t, db.Create(&model.RateLimit{Scope: model.RateLimitScopeChannelModel, ChannelId: 3, ModelName: "m1", Qps: 1, Enabled: true}).Error)
	require.NoError(t, model.RefreshRateLimitCache())

	call := func() int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
		ok := CheckChannelModelRateLimit(c, 3, "m1")
		if ok {
			return http.StatusOK
		}
		return w.Code
	}
	require.Equal(t, http.StatusOK, call())
	require.Equal(t, http.StatusTooManyRequests, call(), "渠道桶是全站共享的：同一秒第二条就该掐")
	require.Equal(t, http.StatusOK, func() int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
		if CheckChannelModelRateLimit(c, 4, "m1") {
			return http.StatusOK
		}
		return w.Code
	}(), "别的渠道不受影响")
}
