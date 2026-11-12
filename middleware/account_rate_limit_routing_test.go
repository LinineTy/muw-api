// @muw-owned
package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 账户桶只在账户确实给得出 key 之后才判：key 全不可用的账户不该吃 QPS、也不该占并发位。
// 判在取 key 之前的话，这类账户会被白扣一笔额度，共享它的其它渠道反而更早撞上限 ——
// 连点两次都必须是"没有可用 key"，不能出现 429。
func TestAccountBudgetChargedOnlyAfterAKeyIsAvailable(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeAccount, AccountId: 9001, Qps: 1, Enabled: true},
	})
	dead := &model.Account{Id: 9001, Name: "dead-keys", Status: common.ChannelStatusEnabled, Key: ""}
	channel := &model.Channel{Id: 9101, Name: "acc", Status: common.ChannelStatusEnabled,
		Type: constant.ChannelTypeOpenAI, BoundAccounts: []*model.Account{dead}}

	for i := 0; i < 2; i++ {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		err := SetupContextForSelectedChannel(c, channel, "gpt-4o")
		require.NotNil(t, err)
		require.NotEqual(t, types.ErrorCodeRateLimitExceeded, err.GetErrorCode(),
			"key 不可用的账户不该吃账户桶（第 %d 次）", i+1)
	}
}

// 反过来：账户确实能给出 key 时，桶满了仍然要回 429 —— 调用方据此换账户或换渠道。
func TestAccountBudgetStillBlocksWhenTheAccountCanServe(t *testing.T) {
	db := setupRateLimitTest(t)
	seedLimits(t, db, []model.RateLimit{
		{Scope: model.RateLimitScopeAccount, AccountId: 9002, Qps: 1, Enabled: true},
	})
	live := &model.Account{Id: 9002, Name: "alive", Status: common.ChannelStatusEnabled, Key: "sk-live"}
	channel := &model.Channel{Id: 9102, Name: "acc2", Status: common.ChannelStatusEnabled,
		Type: constant.ChannelTypeOpenAI, BoundAccounts: []*model.Account{live}}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	require.Nil(t, SetupContextForSelectedChannel(c, channel, "gpt-4o"))

	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	err := SetupContextForSelectedChannel(c2, channel, "gpt-4o")
	require.NotNil(t, err)
	require.Equal(t, types.ErrorCodeRateLimitExceeded, err.GetErrorCode())
}
