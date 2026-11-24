// @muw-owned
package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestBuildFetchModelsHeadersKeyless(t *testing.T) {
	channel := &model.Channel{Type: constant.ChannelTypeOpenAI}

	headers, err := buildFetchModelsHeaders(channel, "sk-test", true)
	require.NoError(t, err)
	require.Empty(t, headers.Get("Authorization"))
	require.Empty(t, headers.Get("X-Api-Key"))

	headers, err = buildFetchModelsHeaders(channel, "sk-test", false)
	require.NoError(t, err)
	require.Equal(t, "Bearer sk-test", headers.Get("Authorization"))
}

func TestBuildFetchModelsHeadersKeylessKeepsOpenCodePublicKey(t *testing.T) {
	channel := &model.Channel{Type: constant.ChannelTypeOpenCodeZen}

	headers, err := buildFetchModelsHeaders(channel, "", true)
	require.NoError(t, err)
	require.NotEmpty(t, headers.Get("Authorization"))

	headers, err = buildFetchModelsHeaders(channel, "", false)
	require.NoError(t, err)
	require.NotEmpty(t, headers.Get("Authorization"))
}
