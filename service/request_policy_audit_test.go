// @muw-owned
package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func policyTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	return c
}

// 多秘钥审计：只记"第几把 + 尾号"，完整密钥绝不进日志。
func TestPolicyEventRecordsKeyIndexAndTailOnly(t *testing.T) {
	c := policyTestContext()
	common.SetContextKey(c, constant.ContextKeyChannelName, "openai-main")
	common.SetContextKey(c, constant.ContextKeyChannelIsMultiKey, true)
	common.SetContextKey(c, constant.ContextKeyChannelMultiKeyIndex, 1)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "sk-abcdefghijklmnop1234")

	event := PolicyEvent{}
	SetPolicyEventAccount(c, &event)

	assert.Equal(t, 2, event.KeyIndex, "下标从 0 起，展示从 1 起")
	assert.Equal(t, "…1234", event.KeyHint)
	assert.Equal(t, "openai-main", event.ChannelName)
	assert.NotContains(t, event.KeyHint, "sk-")
}

// 单 key 的尝试不写"第几把"，免得日志里冒出无意义的 Key #1。
func TestPolicyEventSkipsKeyFieldsForSingleKey(t *testing.T) {
	c := policyTestContext()
	common.SetContextKey(c, constant.ContextKeyChannelIsMultiKey, false)
	common.SetContextKey(c, constant.ContextKeyChannelMultiKeyIndex, 0)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "single-key")

	event := PolicyEvent{}
	SetPolicyEventAccount(c, &event)

	assert.Zero(t, event.KeyIndex)
	assert.Empty(t, event.KeyHint)
}

func TestKeyTailHintMasksShortAndEmptyKeys(t *testing.T) {
	assert.Empty(t, keyTailHint(""))
	assert.Equal(t, "…", keyTailHint("abc"))
	assert.Equal(t, "…cdef", keyTailHint("abcdef"))
}

// 选路跳过要留痕：日志里能读回"哪个渠道 / 哪个账户、因为什么被跳过"。
func TestRecordRoutingSkipKeepsReasonAndChannel(t *testing.T) {
	c := policyTestContext()
	RecordRoutingSkip(c, 42, "backup-channel", "channel_cooling_down")
	RecordAccountRoutingSkip(c, 43, "guard-channel", 7, "acc-7", "account_guard_skip")

	events := RequestPolicy(c).Events()
	require.Len(t, events, 2)
	assert.Equal(t, "skip", events[0].Decision.Action)
	assert.Equal(t, "channel_cooling_down", events[0].Decision.Reason)
	assert.Equal(t, 42, events[0].ChannelID)
	assert.Equal(t, "backup-channel", events[0].ChannelName)
	assert.Equal(t, "routing", events[0].Decision.Source)

	assert.Equal(t, "account_guard_skip", events[1].Decision.Reason)
	assert.Equal(t, 7, events[1].AccountID)
	assert.Equal(t, "acc-7", events[1].AccountName)
}

// 退避时长落在"随后那次重试"的决策事件上，时间轴能直接看出等了多久。
func TestNoteBackoffAttachesToLatestEvent(t *testing.T) {
	c := policyTestContext()
	RecordRoutingSkip(c, 1, "a", "no_available_channel")
	RequestPolicy(c).NoteBackoff(620 * time.Millisecond)

	events := RequestPolicy(c).Events()
	require.Len(t, events, 1)
	assert.Equal(t, int64(620), events[0].BackoffMS)
}

// 失败事件带上剩余重试额度，读日志时不用自己数第几次。
func TestRecordPolicyFailureCarriesBudget(t *testing.T) {
	c := policyTestContext()
	apiErr := types.NewErrorWithStatusCode(assert.AnError, types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)
	RecordPolicyFailure(c, 9, apiErr, PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "global"}, 2)

	events := RequestPolicy(c).Events()
	require.Len(t, events, 2)
	assert.Equal(t, 2, events[0].BudgetLeft)
	assert.Equal(t, "retry_status_matched", events[1].Decision.Reason)
}
