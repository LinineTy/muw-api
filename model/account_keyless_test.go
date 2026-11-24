// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func keylessAccount(id int, key string, multi bool) *Account {
	setting := `{"keyless":true}`
	return &Account{
		Id:      id,
		Status:  common.ChannelStatusEnabled,
		Key:     key,
		Setting: &setting,
		ChannelInfo: ChannelInfo{
			IsMultiKey: multi,
		},
	}
}

func TestKeylessAccountReturnsEmptyKey(t *testing.T) {
	account := keylessAccount(1, "sk-stored-but-ignored", false)
	key, index, apiErr := account.GetNextEnabledKey()
	require.Nil(t, apiErr)
	require.Empty(t, key)
	require.Zero(t, index)
	require.True(t, account.IsKeyless())
}

func TestKeylessAccountIgnoresMultiKeyState(t *testing.T) {
	account := keylessAccount(2, "key-a\nkey-b", true)
	key, index, apiErr := account.GetNextEnabledKey()
	require.Nil(t, apiErr)
	require.Empty(t, key)
	require.Zero(t, index)
}

func TestAccountWithoutKeylessKeepsKey(t *testing.T) {
	account := &Account{Id: 3, Status: common.ChannelStatusEnabled, Key: "sk-test"}
	key, index, apiErr := account.GetNextEnabledKey()
	require.Nil(t, apiErr)
	require.Equal(t, "sk-test", key)
	require.Zero(t, index)
	require.False(t, account.IsKeyless())
}
