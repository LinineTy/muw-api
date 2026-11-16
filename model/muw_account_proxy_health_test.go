// @muw-owned
package model

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 出口连续失败到阈值 ⇒ 一次把名下所有「启用中」的账户停掉；
// 已经被别的原因（停用规则等）停掉的账户不重复写、也不进返回列表。
func TestProxyFailThresholdDisablesOnlyEnabledAccounts(t *testing.T) {
	proxy := &Proxy{Name: "proxy-health-threshold", Type: "http", Host: "10.20.30.40", Port: 17980, Enabled: true}
	require.NoError(t, CreateProxy(proxy))

	setting := fmt.Sprintf(`{"proxy_id":%d}`, proxy.Id)
	enabledA := &Account{Name: "proxy-health-enabled-a", Type: 62, Status: 1, Setting: &setting}
	enabledB := &Account{Name: "proxy-health-enabled-b", Type: 62, Status: 1, Setting: &setting}
	stopped := &Account{Name: "proxy-health-stopped", Type: 62, Status: 3, Setting: &setting,
		OtherInfo: fmt.Sprintf(`{"status_reason":%q}`, ChannelStatusReasonManualRuleRecovered)}
	for _, acc := range []*Account{enabledA, enabledB, stopped} {
		require.NoError(t, DB.Create(acc).Error)
	}
	t.Cleanup(func() {
		DB.Where("name LIKE ?", "proxy-health-%").Delete(&Account{})
		DB.Where("name = ?", "proxy-health-threshold").Delete(&Proxy{})
	})

	// 阈值 2：第一次失败不触发，第二次才触发（且只触发一次，不会每轮重复停）
	tripped, recovered := ApplyProxyProbeResult(proxy, false, "dial tcp: i/o timeout", 500, 2)
	assert.False(t, tripped)
	assert.False(t, recovered)
	tripped, _ = ApplyProxyProbeResult(proxy, false, "dial tcp: i/o timeout", 500, 2)
	assert.True(t, tripped)

	disabled, err := DisableAccountsForProxy(proxy, "dial tcp: i/o timeout")
	require.NoError(t, err)
	assert.Len(t, disabled, 2)

	var after []Account
	require.NoError(t, DB.Where("id IN ?", []int{enabledA.Id, enabledB.Id, stopped.Id}).Order("id asc").Find(&after).Error)
	require.Len(t, after, 3)
	for _, acc := range after {
		info := acc.GetOtherInfo()
		if acc.Id == stopped.Id {
			// 原本就停着的账户：状态与原因都不该被代理探测改写
			assert.Equal(t, 3, acc.Status)
			assert.Equal(t, ChannelStatusReasonManualRuleRecovered, fmt.Sprint(info["status_reason"]))
			assert.Empty(t, info["proxy_last_error"])
			continue
		}
		assert.Equal(t, muwAccountStatusAutoDisabled, acc.Status)
		assert.Equal(t, ChannelStatusReasonProxyUnreachable, fmt.Sprint(info["status_reason"]))
		assert.Equal(t, "dial tcp: i/o timeout", fmt.Sprint(info["proxy_last_error"]))
	}
}

// 出口恢复只拉回「因为代理不可达」停掉的账户：别的原因停用的、以及本来启用的一概不动。
func TestProxyRecoveryOnlyLiftsAccountsStoppedByProxy(t *testing.T) {
	proxy := &Proxy{Name: "proxy-health-recover", Type: "http", Host: "10.20.30.41", Port: 17981, Enabled: true}
	require.NoError(t, CreateProxy(proxy))

	setting := fmt.Sprintf(`{"proxy_id":%d}`, proxy.Id)
	byProxy := &Account{Name: "proxy-health-recover-by-proxy", Type: 62, Status: 3, Setting: &setting,
		OtherInfo: fmt.Sprintf(`{"status_reason":%q}`, ChannelStatusReasonProxyUnreachable)}
	byRule := &Account{Name: "proxy-health-recover-by-rule", Type: 62, Status: 3, Setting: &setting,
		OtherInfo: fmt.Sprintf(`{"status_reason":%q}`, ChannelStatusReasonManualRuleRecovered)}
	live := &Account{Name: "proxy-health-recover-live", Type: 62, Status: 1, Setting: &setting}
	for _, acc := range []*Account{byProxy, byRule, live} {
		require.NoError(t, DB.Create(acc).Error)
	}
	t.Cleanup(func() {
		DB.Where("name LIKE ?", "proxy-health-%").Delete(&Account{})
		DB.Where("name = ?", "proxy-health-recover").Delete(&Proxy{})
	})

	recovered, err := RecoverAccountsForProxy(proxy)
	require.NoError(t, err)
	require.Len(t, recovered, 1)
	assert.Equal(t, byProxy.Id, recovered[0].Id)

	var after []Account
	require.NoError(t, DB.Where("id IN ?", []int{byProxy.Id, byRule.Id, live.Id}).Order("id asc").Find(&after).Error)
	statuses := map[int]int{}
	for _, acc := range after {
		statuses[acc.Id] = acc.Status
	}
	assert.Equal(t, muwAccountStatusEnabled, statuses[byProxy.Id])
	assert.Equal(t, muwAccountStatusAutoDisabled, statuses[byRule.Id])
	assert.Equal(t, muwAccountStatusEnabled, statuses[live.Id])
}
