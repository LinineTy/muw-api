// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

// 选路时按账户排除：被规则点名的账户跳过，另一个账户接手；全被跳过时报没有可用账户。
func TestGetNextEnabledKeyWithAccountExceptSkipsNamedAccount(t *testing.T) {
	setupChannelAccountTestDB(t)

	channel := &Channel{Name: "skip", Type: 1, Key: "", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(channel).Error)
	first := newTestAccount(t, "first")
	second := newTestAccount(t, "second")
	require.NoError(t, BindChannelAccountWithDB(DB, channel.Id, first.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, channel.Id, second.Id, 1))

	loaded, err := GetChannelById(channel.Id, true)
	require.NoError(t, err)
	require.Len(t, loaded.BoundAccounts, 2)

	key, _, account, apiErr := loaded.GetNextEnabledKeyWithAccountExcept(func(candidate *Account) bool {
		return candidate.Id == first.Id
	})
	require.Nil(t, apiErr)
	require.NotNil(t, account)
	require.Equal(t, second.Id, account.Id, "被排除的账户不能选中")
	require.NotEmpty(t, key)

	_, _, _, apiErr = loaded.GetNextEnabledKeyWithAccountExcept(func(*Account) bool { return true })
	require.NotNil(t, apiErr, "全部被排除时要报没有可用账户")
}
