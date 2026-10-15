// @muw-owned
package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func probeTestContext(t *testing.T, body []byte) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	storage, err := common.CreateBodyStorage(body)
	require.NoError(t, err)
	c.Set(common.KeyBodyStorage, storage)
	return c
}

// fast 路径（CombineText 为空）下，小请求要补拼出文本 —— 否则关掉 CountToken 后测活检测会静默不跑。
func TestProbeGuardTextFallsBackOnSmallBody(t *testing.T) {
	body := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)
	req := &dto.GeneralOpenAIRequest{}
	require.NoError(t, common.Unmarshal(body, req))

	text := probeGuardText(probeTestContext(t, body), req, &types.TokenCountMeta{})
	require.Contains(t, text, "hi")
}

// 请求体远超"极短话术"量级 ⇒ 不拼文本（那种请求本来也判不出东西）。
func TestProbeGuardTextSkipsLargeBody(t *testing.T) {
	body := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"` +
		strings.Repeat("x", probeGuardSmallRequestBodyBytes+64) + `"}]}`)
	req := &dto.GeneralOpenAIRequest{}
	require.NoError(t, common.Unmarshal(body, req))

	require.Empty(t, probeGuardText(probeTestContext(t, body), req, &types.TokenCountMeta{}))
}

// 正常路径已经有 CombineText ⇒ 直接复用，不看请求体大小。
func TestProbeGuardTextPrefersExistingCombineText(t *testing.T) {
	body := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)
	req := &dto.GeneralOpenAIRequest{}
	require.NoError(t, common.Unmarshal(body, req))

	meta := &types.TokenCountMeta{CombineText: "already-built"}
	require.Equal(t, "already-built", probeGuardText(probeTestContext(t, body), req, meta))
}
