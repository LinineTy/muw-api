// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/require"
)

func TestBoundAccountKeylessIsSelectable(t *testing.T) {
	channel := &Channel{
		Id:            1,
		Type:          constant.ChannelTypeOpenAI,
		BoundAccounts: []*Account{keylessAccount(11, "", false)},
	}
	key, _, account, apiErr := channel.GetNextEnabledKeyWithAccount()
	require.Nil(t, apiErr)
	require.Empty(t, key)
	require.NotNil(t, account)
	require.Equal(t, 11, account.Id)
	require.True(t, channel.IsKeylessFor(account))
}

func TestLegacyChannelKeylessIgnoresStoredKey(t *testing.T) {
	setting := `{"keyless":true}`
	channel := &Channel{
		Id:      2,
		Type:    constant.ChannelTypeOpenAI,
		Key:     "sk-stored-but-ignored",
		Setting: &setting,
	}
	key, _, account, apiErr := channel.GetNextEnabledKeyWithAccount()
	require.Nil(t, apiErr)
	require.Empty(t, key)
	require.Nil(t, account)
	require.True(t, channel.IsKeylessFor(nil))
}

func TestChannelWithKeylessBoundAccount(t *testing.T) {
	setting := `{"keyless":false}`
	legacy := &Channel{Id: 3, Type: constant.ChannelTypeOpenAI, Key: "sk-legacy", Setting: &setting}
	require.False(t, legacy.IsKeylessFor(nil))
	require.True(t, legacy.IsKeylessFor(keylessAccount(12, "", false)))
	require.False(t, legacy.IsKeylessFor(&Account{Id: 13, Status: common.ChannelStatusEnabled, Key: "sk"}))
}
