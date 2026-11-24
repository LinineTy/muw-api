// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/require"
)

func TestSettingForAccountFollowsSelectedCredential(t *testing.T) {
	primarySetting := `{"proxy":"http://primary.example:7890","proxy_id":1}`
	selectedSetting := `{"proxy":"http://selected.example:7890","proxy_id":2,"keyless":true}`
	channel := &Channel{
		Id:      1,
		Type:    constant.ChannelTypeOpenAI,
		Setting: &primarySetting,
		Account: &Account{Id: 1, Setting: &primarySetting},
	}
	selected := &Account{Id: 2, Setting: &selectedSetting}

	setting := channel.SettingForAccount(selected)
	require.Equal(t, "http://selected.example:7890", setting.Proxy)
	require.Equal(t, 2, setting.ProxyId)
	require.True(t, setting.Keyless)
}

func TestSettingForAccountClearsPrimaryProxyWhenSelectedAccountHasNone(t *testing.T) {
	primarySetting := `{"proxy":"http://primary.example:7890","proxy_id":1}`
	selectedSetting := `{"keyless":true}`
	channel := &Channel{
		Id:      1,
		Type:    constant.ChannelTypeOpenAI,
		Setting: &primarySetting,
		Account: &Account{Id: 1, Setting: &primarySetting},
	}
	setting := channel.SettingForAccount(&Account{Id: 2, Setting: &selectedSetting})
	require.Empty(t, setting.Proxy)
	require.Zero(t, setting.ProxyId)
	require.True(t, setting.Keyless)
}

func TestSettingForAccountWithoutAccountKeepsChannelSetting(t *testing.T) {
	setting := `{"proxy":"http://channel.example:7890"}`
	channel := &Channel{Id: 2, Type: constant.ChannelTypeOpenAI, Setting: &setting}
	got := channel.SettingForAccount(nil)
	require.Equal(t, "http://channel.example:7890", got.Proxy)
	require.False(t, got.Keyless)
}
