// @muw-owned
package service

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSanitizeProxyForAuditStripsCredentials(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:7890", sanitizeProxyForAudit("http://user:pass@127.0.0.1:7890"))
	require.Equal(t, "socks5://proxy.example:1080", sanitizeProxyForAudit("socks5://user:pass@proxy.example:1080"))
	require.Equal(t, "", sanitizeProxyForAudit(""))
	require.Equal(t, "***", sanitizeProxyForAudit("not a url"))
}

func TestAppendRelayLogAdminInfoRecordsProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{
		Proxy:   "http://user:pass@10.0.0.1:7890",
		ProxyId: 7,
	})

	other := model.NewLogOther()
	AppendRelayLogAdminInfo(c, nil, other)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(other.JSONString()), &decoded))
	admin, ok := decoded["admin_info"].(map[string]any)
	require.True(t, ok)
	proxy, ok := admin["proxy"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, proxy["used"])
	require.Equal(t, float64(7), proxy["id"])
	require.Equal(t, "http://10.0.0.1:7890", proxy["url"])
}

func TestAppendRelayLogAdminInfoRecordsDirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{})

	other := model.NewLogOther()
	AppendRelayLogAdminInfo(c, nil, other)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(other.JSONString()), &decoded))
	admin, ok := decoded["admin_info"].(map[string]any)
	require.True(t, ok)
	proxy, ok := admin["proxy"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, proxy["used"])
	require.NotContains(t, proxy, "url")
}
