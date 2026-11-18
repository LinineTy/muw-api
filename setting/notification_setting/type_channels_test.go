// @muw-owned
package notification_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

// 没配过的类型 = 站点开着的全部通道：老部署不改配置也不会少发。
func TestTypeChannelsDefaultAllowsEverything(t *testing.T) {
	require.NoError(t, SetTypeChannelsFromJSONString(""))

	for _, channel := range []string{dto.NotifyTypeWeb, dto.NotifyTypeEmail, dto.NotifyTypeWebhook} {
		require.True(t, TypeChannelAllowed(dto.NotifyTypeAccountProbe, channel), channel)
	}
}

// 管理员按类型挑通道：这类只走站内，邮件就不该再发。
func TestTypeChannelsRestrictPerType(t *testing.T) {
	require.NoError(t, SetTypeChannelsFromJSONString(
		`{"account_probe":["web"],"quota_exceed":["web","email"]}`,
	))
	t.Cleanup(func() { _ = SetTypeChannelsFromJSONString("") })

	require.True(t, TypeChannelAllowed(dto.NotifyTypeAccountProbe, dto.NotifyTypeWeb))
	require.False(t, TypeChannelAllowed(dto.NotifyTypeAccountProbe, dto.NotifyTypeEmail))

	require.True(t, TypeChannelAllowed(dto.NotifyTypeQuotaExceed, dto.NotifyTypeEmail))
	// 没配过的类型照旧全开
	require.True(t, TypeChannelAllowed(dto.NotifyTypeChannelTest, dto.NotifyTypeEmail))
}

// 一个都不勾 = 这类整类停发，站内也不例外。
func TestTypeChannelsCanSilenceTypeCompletely(t *testing.T) {
	require.NoError(t, SetTypeChannelsFromJSONString(`{"account_probe":[]}`))
	t.Cleanup(func() { _ = SetTypeChannelsFromJSONString("") })

	require.False(t, TypeChannelAllowed(dto.NotifyTypeAccountProbe, dto.NotifyTypeWeb))
	require.False(t, TypeChannelAllowed(dto.NotifyTypeAccountProbe, dto.NotifyTypeEmail))
}

// 渠道更新类通知带后缀（channel_update_503），配置写在分类上也要生效。
func TestTypeChannelsFollowsCategoryForSuffixedTypes(t *testing.T) {
	require.NoError(t, SetTypeChannelsFromJSONString(`{"channel_update":["web"]}`))
	t.Cleanup(func() { _ = SetTypeChannelsFromJSONString("") })

	require.True(t, TypeChannelAllowed("channel_update_503", dto.NotifyTypeWeb))
	require.False(t, TypeChannelAllowed("channel_update_503", dto.NotifyTypeEmail))
}

func TestTypeChannelsRejectsUnknownChannel(t *testing.T) {
	_, err := ParseTypeChannels(`{"account_probe":["telegram"]}`)
	require.Error(t, err)
}

// 默认关的类型在没配过通道时一个通道都不给（等价于设置页一个都不勾）；
// 管理员配置后按配置投递。默认开的类型仍回落到站点全部通道。
func TestDefaultDisabledTypesAreOffUntilConfigured(t *testing.T) {
	require.NoError(t, SetTypeChannelsFromJSONString("{}"))
	testTypes := []string{
		dto.NotifyTypeRedemptionClaim,
		dto.NotifyTypeQuotaAdjusted,
		dto.NotifyTypePaymentFailed,
		dto.NotifyTypeSubscriptionAutoRenewFailed,
		dto.NotifyTypeSubscriptionEnded,
		dto.NotifyTypeSecuritySession,
		dto.NotifyTypeSecurityToken,
		dto.NotifyTypeInviteActivated,
		dto.NotifyTypeGroupChange,
	}
	for _, typ := range testTypes {
		if got := TypeChannelsFor(typ); len(got) != 0 {
			t.Fatalf("%q 默认应为空通道，实际 %v", typ, got)
		}
	}
	if got := TypeChannelsFor(dto.NotifyTypeTopUpSuccess); len(got) == 0 {
		t.Fatal("默认开的类型应回落到站点全部通道")
	}

	require.NoError(t, SetTypeChannelsFromJSONString(`{"redemption_claim":["web"]}`))
	t.Cleanup(func() { _ = SetTypeChannelsFromJSONString("{}") })
	if got := TypeChannelsFor(dto.NotifyTypeRedemptionClaim); len(got) != 1 || got[0] != dto.NotifyTypeWeb {
		t.Fatalf("配置后应按配置投递，实际 %v", got)
	}
}
