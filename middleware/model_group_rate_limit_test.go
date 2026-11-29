// @muw-owned
package middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"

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
	// 每个用例换一套内存计数（键里带用户/组，跨用例会互相影响）
	inMemoryRateLimiter = common.InMemoryRateLimiter{}
	inMemoryRateLimiter.Init(time.Minute)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ModelGroup{}, &model.RateLimit{}))
	prev := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = prev })
	return db
}

func seedLimits(t *testing.T, db *gorm.DB, rows []model.RateLimit) {
	require.NoError(t, db.Create(&rows).Error)
	require.NoError(t, model.RefreshRateLimitCache())
}

func seedGroup(t *testing.T, db *gorm.DB, name string) model.ModelGroup {
	group := model.ModelGroup{Name: name, DisplayName: name, Enabled: true}
	require.NoError(t, db.Create(&group).Error)
	return group
}

func buildEngine(userId int, group string, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("id", userId)
		common.SetContextKey(c, constant.ContextKeyUsingGroup, group)
		c.Next()
	})
	r.Use(ModelGroupRateLimit())
	r.POST("/v1/chat/completions", handler)
	return r
}

func okHandler(c *gin.Context) { c.Status(http.StatusOK) }

func hit(r *gin.Engine) int {
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	r.ServeHTTP(w, req)
	return w.Code
}

// gatewayCall 造一个只跑"选完渠道那一组"限速的最小引擎，返回 (渠道, 模型) → 状态码。
// groupName 是本次请求实际使用的分组串（模型组那几档按它匹配）。
func gatewayCall(userId int, groupName string) func(channelId int, modelName string) int {
	return func(channelId int, modelName string) int {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("id", userId)
			common.SetContextKey(c, constant.ContextKeyUsingGroup, groupName)
			c.Next()
		})
		r.POST("/v1/chat/completions", func(c *gin.Context) {
			if apiErr := CheckGatewayRateLimit(c, channelId, modelName); apiErr != nil {
				c.JSON(apiErr.StatusCode, gin.H{"error": apiErr.Error()})
				return
			}
			c.Status(http.StatusOK)
		})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", nil))
		return w.Code
	}
}

// 用户档：QPS=1 ⇒ 同一秒第 2 条被掐，且只影响该用户。
func TestUserScopeQps(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, Qps: 1, Enabled: true},
	})

	mine := buildEngine(7, "default", okHandler)
	require.Equal(t, http.StatusOK, hit(mine))
	require.Equal(t, http.StatusTooManyRequests, hit(mine))

	require.Equal(t, http.StatusOK, hit(buildEngine(8, "default", okHandler)))
}

// 通配档（user_id=0）：对所有用户生效，但**各自计数**。
func TestAllUsersScopeCountsPerUser(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 0, Qps: 1, Enabled: true},
	})

	mine := buildEngine(7, "default", okHandler)
	require.Equal(t, http.StatusOK, hit(mine))
	require.Equal(t, http.StatusTooManyRequests, hit(mine))

	// 其他用户有独立额度，不受 7 达到上限影响
	require.Equal(t, http.StatusOK, hit(buildEngine(8, "default", okHandler)))
}

// 用户组档：只在该组命中（用户组名 ≠ 模型组名时不该命中）。
func TestUserGroupScopeMatchesUsingGroup(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUserGroup, GroupName: "vip", Qps: 1, Enabled: true},
	})

	inVip := buildEngine(7, "vip", okHandler)
	require.Equal(t, http.StatusOK, hit(inVip))
	require.Equal(t, http.StatusTooManyRequests, hit(inVip))

	// 不在 vip 组 ⇒ 不命中
	require.Equal(t, http.StatusOK, hit(buildEngine(7, "default", okHandler)))
}

// 模型组档：用户组名与模型组同名时命中。
func TestModelGroupScopeMatchesGroupName(t *testing.T) {
	db := setupRateLimitTest(t)
	group := seedGroup(t, db, "high")
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeModelGroup, ModelGroupId: group.Id, Qps: 1, Enabled: true},
	})

	inHigh := buildEngine(7, "high", okHandler)
	require.Equal(t, http.StatusOK, hit(inHigh))
	require.Equal(t, http.StatusTooManyRequests, hit(inHigh))

	require.Equal(t, http.StatusOK, hit(buildEngine(7, "default", okHandler)))
}

// 通用窗口档：窗口与次数可配（老的分钟级窗口靠它原样搬进来）。
func TestCustomWindowScope(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, WindowSeconds: 120, WindowTotal: 1, Enabled: true},
	})

	mine := buildEngine(7, "default", okHandler)
	require.Equal(t, http.StatusOK, hit(mine))
	require.Equal(t, http.StatusTooManyRequests, hit(mine))
}

// 成功档：只有成功的请求才计数 —— 失败的请求不占额度。
func TestSuccessWindowCountsOnlySuccessfulRequests(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, WindowSeconds: 60, WindowSuccess: 1, Enabled: true},
	})

	status := http.StatusInternalServerError
	r := buildEngine(7, "default", func(c *gin.Context) { c.Status(status) })

	// 第 1 条失败 ⇒ 不占成功额度
	require.Equal(t, http.StatusInternalServerError, hit(r))
	// 第 2 条成功 ⇒ 用掉这 1 次
	status = http.StatusOK
	require.Equal(t, http.StatusOK, hit(r))
	// 第 3 条：成功数已满 ⇒ 429
	require.Equal(t, http.StatusTooManyRequests, hit(r))
}

// 渠道桶：全站共享一个桶 —— 换个用户打同一个渠道的同一个模型，照样掐。
func TestChannelModelBucketIsSharedAcrossUsers(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeChannelModel, ChannelId: 3, ModelName: "m1", Qps: 1, Enabled: true},
	})

	call := gatewayCall(0, "default")
	require.Equal(t, http.StatusOK, call(3, "m1"))
	require.Equal(t, http.StatusTooManyRequests, call(3, "m1"))
	// 别的渠道不受影响
	require.Equal(t, http.StatusOK, call(4, "m1"))
}

// 渠道桶：整条渠道一个全站共享桶 —— 同一渠道上换个模型照样掐，别的渠道有自己的桶。
func TestChannelBucketIsSharedAcrossModels(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeChannel, ChannelId: 3, Qps: 1, Enabled: true},
	})

	call := gatewayCall(7, "low")
	require.Equal(t, http.StatusOK, call(3, "m1"))
	require.Equal(t, http.StatusTooManyRequests, call(3, "m2"), "同一渠道换个模型共用这个桶")
	require.Equal(t, http.StatusOK, call(4, "m1"), "别的渠道不受影响")
}

// 渠道 × 模型组：只在该渠道 + 该模型组命中；别的渠道或别的分组都不算。
func TestChannelModelGroupScope(t *testing.T) {
	db := setupRateLimitTest(t)
	group := seedGroup(t, db, "low")
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeChannelModelGroup, ChannelId: 3, ModelGroupId: group.Id, Qps: 1, Enabled: true},
	})

	call := gatewayCall(7, "low")
	require.Equal(t, http.StatusOK, call(3, "m1"))
	require.Equal(t, http.StatusTooManyRequests, call(3, "m2"))
	require.Equal(t, http.StatusOK, call(4, "m1"), "别的渠道不命中")
	require.Equal(t, http.StatusOK, gatewayCall(7, "high")(3, "m1"), "别的模型组不命中")
}

// 用户 × 渠道（不分模型）与 用户 × 模型（不分渠道）：两条独立的档，各掐各的。
func TestUserChannelAndUserModelScopes(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUserChannel, UserId: 7, ChannelId: 3, Qps: 1, Enabled: true},
		{Scope: model.RateLimitScopeUserModel, UserId: 7, ModelName: "m9", Qps: 1, Enabled: true},
	})

	call := gatewayCall(7, "low")
	require.Equal(t, http.StatusOK, call(3, "m1"))
	require.Equal(t, http.StatusTooManyRequests, call(3, "m2"), "用户 × 渠道不分模型")
	require.Equal(t, http.StatusOK, call(4, "m1"), "别的渠道不算他头上")

	// 用户 × 模型：同一模型换个渠道（不限渠道）照样掐
	require.Equal(t, http.StatusOK, gatewayCall(8, "low")(9, "m9"))
	require.Equal(t, http.StatusOK, call(9, "m9"))
	require.Equal(t, http.StatusTooManyRequests, call(9, "m9"), "用户 × 模型不分渠道")
}

// 成功档：失败不占额度（含流式失败：HTTP 200 但 StreamStatus 标了 failed）。内存与 Redis 两条路都要过。
func TestSuccessWindowIgnoresStreamFailures(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			db := setupRateLimitTest(t)
			if backend == "redis" {
				useRateLimitMiniRedis(t)
			}
			seedLimits(t, db, []model.RateLimit{
				{Scope: model.RateLimitScopeUser, UserId: 7, WindowSeconds: 60, WindowSuccess: 1, Enabled: true},
			})

			failed := false
			r := buildEngine(7, "default", func(c *gin.Context) {
				status := relaycommon.NewStreamStatus()
				if failed {
					status.MarkFailed("server_error", "", 0)
				} else {
					status.MarkCompleted()
				}
				common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
				c.Status(http.StatusOK)
			})

			failed = true
			require.Equal(t, http.StatusOK, hit(r))
			failed = false
			require.Equal(t, http.StatusOK, hit(r))
			require.Equal(t, http.StatusTooManyRequests, hit(r))
		})
	}
}

// 成功档的占位：前一条还在飞时，后面的请求不能超额；收尾按结果决定是否计入。
func TestSuccessWindowReservesInflightAdmission(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, WindowSeconds: 60, WindowSuccess: 1, Enabled: true},
	})

	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	r := buildEngine(7, "default", func(c *gin.Context) {
		status := relaycommon.NewStreamStatus()
		status.MarkFailed("server_error", "", 0)
		common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
		once.Do(func() { close(entered) })
		<-release
		c.Status(http.StatusOK)
	})

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		require.Equal(t, http.StatusOK, hit(r))
	}()
	<-entered
	// 第一条还在飞 ⇒ 占位挡住第二条
	require.Equal(t, http.StatusTooManyRequests, hit(r))
	close(release)
	<-finished
	// 第一条失败了 ⇒ 没占成功额度，可以再来
	require.Equal(t, http.StatusOK, hit(r))
}

// 选完渠道那一组只造错误、不写响应：写响应的地方只该有一处，否则调用方以为拿到了渠道，
// 会继续把请求打到上游（还照常计费）。
func TestCheckGatewayRateLimitReturnsErrorWithoutWriting(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeModel, ModelName: "m1", Rpm: 1, Enabled: true},
	})

	var got []*types.NewAPIError
	r := gin.New()
	r.POST("/v1/chat/completions", func(c *gin.Context) {
		apiErr := CheckGatewayRateLimit(c, 3, "m1")
		got = append(got, apiErr)
		if apiErr == nil {
			c.Status(http.StatusOK)
		}
	})
	hitOnce := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", nil))
		return w
	}

	w := hitOnce()
	require.Nil(t, got[0], "第一条应放行")
	require.Equal(t, http.StatusOK, w.Code)

	w = hitOnce()
	require.NotNil(t, got[1], "第二条超限：返回错误交调用方处理")
	require.Equal(t, http.StatusTooManyRequests, got[1].StatusCode)
	require.Equal(t, types.ErrorCodeRateLimitExceeded, got[1].GetErrorCode())
	require.True(t, types.IsSkipRetryError(got[1]), "同一档对所有渠道一致，不该重试")
	require.Equal(t, 0, w.Body.Len(), "超限时这一层不该自己写响应")
}

// 并发档：同时在飞超过上限就掐（直接 429、不排队），收尾释放后又能进。
func TestUserScopeConcurrencyCapsInflight(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, Concurrency: 1, Enabled: true},
	})

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	engine := buildEngine(7, "default", func(c *gin.Context) {
		entered <- struct{}{}
		<-release
		c.Status(http.StatusOK)
	})

	first := make(chan int, 1)
	go func() { first <- hit(engine) }()
	<-entered

	require.Equal(t, http.StatusTooManyRequests, hit(engine), "第一条还在飞 ⇒ 第二条被并发上限掐")
	require.Equal(t, http.StatusOK, hit(buildEngine(8, "default", okHandler)), "别的用户各算各的")

	close(release)
	require.Equal(t, http.StatusOK, <-first)
	require.Equal(t, http.StatusOK, hit(buildEngine(7, "default", okHandler)), "收尾释放后能再进")
}

// 并发上限与成功上限共用同一个在飞位：一条档同时配两者时互不打乱。
func TestConcurrencySharesInflightSlotWithSuccessWindow(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{
			Scope: model.RateLimitScopeUser, UserId: 7,
			WindowSeconds: 60, WindowSuccess: 1, Concurrency: 2, Enabled: true,
		},
	})

	require.Equal(t, http.StatusOK, hit(buildEngine(7, "default", okHandler)))
	require.Equal(t, http.StatusTooManyRequests, hit(buildEngine(7, "default", okHandler)),
		"成功上限满 ⇒ 第二条被掐（在飞位在收尾时已释放）")
}

// 只配并发上限的档也算"配了指标"（HasAny 认不得它的话整条会被跳过）。
func TestConcurrencyOnlyRuleIsActive(t *testing.T) {
	require.True(t, model.RateLimitRule{Concurrency: 1}.HasAny())
	require.False(t, model.RateLimitRule{}.HasAny())
	require.False(t, model.RateLimitRule{WindowSeconds: 60}.HasAny(), "只有窗口没有数值 = 空档")
}

// 内存在飞计数：cap<=0 表示这档没配并发上限（只借道占成功位），不设限。
func TestAcquireInflightHonoursCap(t *testing.T) {
	key := "MGRLI:test:acquire"
	require.True(t, acquireInflight(key, 1))
	require.False(t, acquireInflight(key, 1))
	require.True(t, acquireInflight(key, 0), "cap=0 = 没配并发上限")
	releaseInflight(key)
	releaseInflight(key)
	require.True(t, acquireInflight(key, 1), "全部释放后又能占")
	releaseInflight(key)
}

// 漏收尾留下的残位必须到期作废：只看"整个键最后一次被碰的时间"时，满命中也会刷新它，
// 于是只要有人持续来撞，位子就永远续命，渠道一直报"已达并发上限"（生产 GLM-5.3 #39 就是这么卡死的）。
func TestInflightSlotsExpire(t *testing.T) {
	key := "MGRLI:test:expire"
	require.True(t, acquireInflight(key, 1))
	require.False(t, acquireInflight(key, 1), "占满时拒绝")

	// 把这个位子拨到过期之前
	inflightLock.Lock()
	inflightEntries[key].slots[0] = time.Now().Add(-inflightIdleTTL - time.Minute)
	inflightLock.Unlock()

	require.True(t, acquireInflight(key, 1), "残位到期后可以重新占位")
	// 不断有人来撞也不会让残位续命
	inflightLock.Lock()
	inflightEntries[key].slots[0] = time.Now().Add(-inflightIdleTTL - time.Minute)
	inflightEntries[key].slots = append(inflightEntries[key].slots, time.Now())
	inflightLock.Unlock()
	require.False(t, acquireInflight(key, 1), "新占的位子仍然算数")

	releaseInflight(key)
	releaseInflight(key)
	require.True(t, acquireInflight(key, 1), "全部释放后又能占")
	releaseInflight(key)
}

// 占位必须按"每次尝试"收尾：重试前不归还的话，一个重试两次的请求会被自己上一次的占位
// 挡住（并发上限 1 时最明显：第二次尝试直接 429），账户级这种小上限的桶尤其吃亏。
func TestReleaseGatewayRateLimitPerAttempt(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeChannel, ChannelId: 4242, Concurrency: 1, Enabled: true},
	})

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	require.Nil(t, CheckGatewayRateLimit(c, 4242, "m1"), "第一次尝试占到位")
	require.NotNil(t, CheckGatewayRateLimit(c, 4242, "m1"), "没归还时，第二次尝试被上一次的占位挡住")

	// 第一次尝试失败：归还，重试可以重新占
	ReleaseGatewayRateLimitReservations(c, false)
	require.Nil(t, CheckGatewayRateLimit(c, 4242, "m1"), "归还后重试能重新占位")
	require.NotNil(t, CheckGatewayRateLimit(c, 4242, "m1"), "同一次尝试里再判仍然超限")

	// 收尾幂等：重复调用不 panic，也不再多动计数
	ReleaseGatewayRateLimitReservations(c, true)
	ReleaseGatewayRateLimitReservations(c, true)
	require.Nil(t, CheckGatewayRateLimit(c, 4242, "m1"))
	ReleaseGatewayRateLimitReservations(c, false)
}

// 在飞键的存活时间要按档分开：只有并发上限时活满 inflightIdleTTL（跑一小时的长流式
// 请求不能被当成已结束）；配了成功上限时仍按窗口失效 —— 漏收尾的位若活得比窗口久，
// 会一直算进 done+inflight，把整个成功档卡住。
func TestInflightKeyTTLFollowsTheBucketKind(t *testing.T) {
	db := setupRateLimitTest(t)
	_, client := useRateLimitMiniRedis(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, Concurrency: 2, Enabled: true},
		{
			Scope: model.RateLimitScopeUser, UserId: 8,
			WindowSeconds: 60, WindowSuccess: 10, Concurrency: 2, Enabled: true,
		},
	})

	concurrencyOnly := model.UserRateLimitRules(7, "default")
	require.Len(t, concurrencyOnly, 1)
	first, outcome := reserveInflight(concurrencyOnly[0], false)
	require.Equal(t, inflightAllowed, outcome)
	defer first.Complete(false)

	ttl, err := client.TTL(context.Background(),
		fmt.Sprintf("%s:mg:%s:i", redisRateLimitNamespace, concurrencyOnly[0].Key)).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, 50*time.Minute, "只有并发上限时在飞位要活满 inflightIdleTTL")

	withSuccessLimit := model.UserRateLimitRules(8, "default")
	require.Len(t, withSuccessLimit, 1)
	second, outcome := reserveInflight(withSuccessLimit[0], true)
	require.Equal(t, inflightAllowed, outcome)
	defer second.Complete(false)

	ttl, err = client.TTL(context.Background(),
		fmt.Sprintf("%s:mg:%s:i", redisRateLimitNamespace, withSuccessLimit[0].Key)).Result()
	require.NoError(t, err)
	require.LessOrEqual(t, ttl, 2*time.Minute, "有成功上限时在飞位跟着窗口失效")
}

// Redis 路径：并发档的占位/释放走 Lua（与内存路径行为一致）。
func TestConcurrencyCapOnRedisPath(t *testing.T) {
	db := setupRateLimitTest(t)
	_, client := useRateLimitMiniRedis(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUser, UserId: 7, Concurrency: 1, Enabled: true},
	})

	rules := model.UserRateLimitRules(7, "default")
	require.Len(t, rules, 1)

	first, outcome := reserveInflight(rules[0], false)
	require.Equal(t, inflightAllowed, outcome)

	inflightKey := fmt.Sprintf("%s:mg:%s:i", redisRateLimitNamespace, rules[0].Key)
	value, err := client.Get(context.Background(), inflightKey).Int()
	require.NoError(t, err)
	require.Equal(t, 1, value, "占位要真的落在在飞键上（走的是 Lua，不是内存兜底）")

	_, outcome = reserveInflight(rules[0], false)
	require.Equal(t, inflightConcurrencyFull, outcome, "同时在飞 1 个 ⇒ 第二个直接掐")

	first.Complete(true)
	value, err = client.Get(context.Background(), inflightKey).Int()
	require.NoError(t, err)
	require.Equal(t, 0, value, "收尾要释放那一格")

	_, outcome = reserveInflight(rules[0], false)
	require.Equal(t, inflightAllowed, outcome, "释放后能再占")
}

// Redis 路径：成功上限满与并发满要分得开（Lua 的两个分支各走一次）。
func TestInflightOutcomeSeparatesSuccessAndConcurrency(t *testing.T) {
	db := setupRateLimitTest(t)
	useRateLimitMiniRedis(t)
	seedLimits(t, db, []model.RateLimit{
		{
			Scope: model.RateLimitScopeUser, UserId: 7,
			WindowSeconds: 60, WindowSuccess: 1, Concurrency: 5, Enabled: true,
		},
	})

	rules := model.UserRateLimitRules(7, "default")
	require.Len(t, rules, 1)

	first, outcome := reserveInflight(rules[0], true)
	require.Equal(t, inflightAllowed, outcome)
	first.Complete(true) // 计一次成功

	_, outcome = reserveInflight(rules[0], true)
	require.Equal(t, inflightSuccessFull, outcome, "成功上限满 ⇒ 报成功满（并发还有 5 格）")

	// 并发侧独立：并发 1 的档即使成功上限没满，第二个在飞也是并发满
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeModel, ModelName: "m-conc", Concurrency: 1, Enabled: true},
	})
	concurrent := model.GatewayRateLimitRules(7, 0, "m-conc", "default")
	require.Len(t, concurrent, 1)
	held, outcome := reserveInflight(concurrent[0], false)
	require.Equal(t, inflightAllowed, outcome)
	_, outcome = reserveInflight(concurrent[0], false)
	require.Equal(t, inflightConcurrencyFull, outcome)
	held.Complete(false)
}

// gatewayErr 跑一次"选完渠道那一组"限速，把错误原样带回来（看它带不带 SkipRetry）。
func gatewayErr(userId int, groupName string, channelId int, modelName string) *types.NewAPIError {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("id", userId)
		common.SetContextKey(c, constant.ContextKeyUsingGroup, groupName)
		c.Next()
	})
	var captured *types.NewAPIError
	r.POST("/v1/chat/completions", func(c *gin.Context) {
		captured = CheckGatewayRateLimit(c, channelId, modelName)
		c.Status(http.StatusOK)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/chat/completions", nil))
	return captured
}

// 渠道桶超限只说明这一条渠道满了：换一条渠道就是另一个桶，错误不该带 SkipRetry。
func TestChannelRateLimitAllowsAnotherChannel(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeChannel, ChannelId: 5, Qps: 1, Enabled: true},
	})

	require.Nil(t, gatewayErr(7, "default", 5, "gpt-4o"))
	err := gatewayErr(7, "default", 5, "gpt-4o")
	require.NotNil(t, err)
	require.Equal(t, types.ErrorCodeRateLimitExceeded, err.GetErrorCode())
	require.False(t, types.IsSkipRetryError(err), "渠道桶应允许换渠道重试")

	// 另一条渠道是另一个桶，不受影响
	require.Nil(t, gatewayErr(7, "default", 6, "gpt-4o"))
}

// 用户侧桶对所有渠道一致：重试没有意义，仍然当轮终止。
func TestUserRateLimitKeepsSkipRetry(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeUserModel, UserId: 7, ModelName: "gpt-4o", Qps: 1, Enabled: true},
	})

	require.Nil(t, gatewayErr(7, "default", 5, "gpt-4o"))
	err := gatewayErr(7, "default", 5, "gpt-4o")
	require.NotNil(t, err)
	require.True(t, types.IsSkipRetryError(err), "用户 × 模型的额度对所有渠道一致")
}
