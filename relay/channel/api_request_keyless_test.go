// @muw-owned
package channel

import (
	"net/http"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

func keylessRelayInfo(keyless bool) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{Keyless: keyless},
		},
	}
}

func TestApplyKeylessAuthPolicyStripsCredentialHeaders(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer sk-test")
	headers.Set("X-Api-Key", "sk-test")
	headers.Set("Api-Key", "sk-test")
	headers.Set("X-Goog-Api-Key", "sk-test")
	headers.Set("Content-Type", "application/json")

	ApplyKeylessAuthPolicy(keylessRelayInfo(true), &headers)

	require.Empty(t, headers.Get("Authorization"))
	require.Empty(t, headers.Get("X-Api-Key"))
	require.Empty(t, headers.Get("Api-Key"))
	require.Empty(t, headers.Get("X-Goog-Api-Key"))
	require.Equal(t, "application/json", headers.Get("Content-Type"))
}

func TestApplyKeylessAuthPolicyKeepsOpenCodePublicKey(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer public")
	info := keylessRelayInfo(true)
	info.ChannelMeta.ChannelType = 62

	ApplyKeylessAuthPolicy(info, &headers)

	require.Equal(t, "Bearer public", headers.Get("Authorization"))
}

func TestApplyKeylessAuthPolicyLeavesKeyedRequests(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer sk-test")

	ApplyKeylessAuthPolicy(keylessRelayInfo(false), &headers)

	require.Equal(t, "Bearer sk-test", headers.Get("Authorization"))
}

func TestApplyKeylessAuthPolicyStripsRealtimeKey(t *testing.T) {
	headers := http.Header{}
	headers.Set("Sec-WebSocket-Protocol", "realtime, openai-insecure-api-key.sk-test, openai-beta.realtime-v1")

	ApplyKeylessAuthPolicy(keylessRelayInfo(true), &headers)

	require.Equal(t, "realtime, openai-beta.realtime-v1", headers.Get("Sec-WebSocket-Protocol"))
}
