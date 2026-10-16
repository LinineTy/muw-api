// @muw-owned
package model

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 建出口时只给 type/host/port —— 回填与「手填即新建」走的都是这条路径。
// ⚠️ 2026-10-17 生产事故的护栏：列标签写成**空的** `default:` 会让 GORM 认为"零值交给库默认"，
// 于是 INSERT 里根本不带这些列；而 varchar 列是 NOT NULL 且没有库默认值 ⇒ MySQL 严格模式
// 直接 `Error 1364: Field 'username' doesn't have a default value`，出口建不出来
// （SQLite 侧同样会 `NOT NULL constraint failed`，所以这个用例两边都能拦）。
func TestCreateProxyWithZeroValueFields(t *testing.T) {
	proxy := &Proxy{Type: "http", Host: "127.0.0.1", Port: 17890, Enabled: true}
	require.NoError(t, CreateProxy(proxy))
	require.NotZero(t, proxy.Id)

	got, err := GetProxyById(proxy.Id)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "127.0.0.1", got.Host)
	assert.Empty(t, got.Username)
	assert.Empty(t, got.Password)
	assert.Empty(t, got.Remark)
	assert.Empty(t, got.LastError)
	assert.True(t, got.Enabled)
}

// 显式停用的出口必须真的落成"停用"：同一条陷阱（零值 false 被省掉 ⇒ 库默认把它翻成启用）。
func TestCreateProxyKeepsExplicitDisabled(t *testing.T) {
	proxy := &Proxy{Type: "socks5", Host: "10.0.0.9", Port: 17901, Enabled: false}
	require.NoError(t, CreateProxy(proxy))

	got, err := GetProxyById(proxy.Id)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.False(t, got.Enabled)
}

// 回填幂等：第一次把同址的两个账户实体化（只建一条代理、两个账户都回写 proxy_id），
// 第二次不再建也不再改。
func TestBackfillProxiesFromAccountSettingsIsIdempotent(t *testing.T) {
	const addr = "169.254.77.77:19999"
	setting := fmt.Sprintf(`{"proxy":"http://user:pw@%s"}`, addr)

	base, err := BackfillProxiesFromAccountSettings(true) // 先取一条干跑基线（不让别的用例的账户干扰断言）
	require.NoError(t, err)

	seed := func(name, setting string) *Account {
		acc := &Account{Name: name, Type: 62, Status: 1, Setting: &setting}
		require.NoError(t, DB.Create(acc).Error)
		return acc
	}
	a1 := seed("proxy-backfill-test-a", setting)
	a2 := seed("proxy-backfill-test-b", setting)
	already := fmt.Sprintf(`{"proxy_id":%d}`, 999999)
	a3 := seed("proxy-backfill-test-c", already)
	defer func() {
		DB.Where("name LIKE ?", "proxy-backfill-test-%").Delete(&Account{})
	}()

	first, err := BackfillProxiesFromAccountSettings(false)
	require.NoError(t, err)
	assert.Equal(t, base.Created+1, first.Created, "同址的两个账户只该建一条代理")
	assert.Zero(t, first.Failed)

	// 两个老串账户都该回写 proxy_id，已带 proxy_id 的那个不该被动
	for _, acc := range []*Account{a1, a2} {
		var fresh Account
		require.NoError(t, DB.First(&fresh, acc.Id).Error)
		assert.Greater(t, fresh.GetSetting().ProxyId, 0)
		assert.Contains(t, fresh.GetSetting().Proxy, addr, "老串必须原样保留（回退路径）")
	}
	var fresh3 Account
	require.NoError(t, DB.First(&fresh3, a3.Id).Error)
	assert.Equal(t, 999999, fresh3.GetSetting().ProxyId, "已带 proxy_id 的账户应原样跳过")

	second, err := BackfillProxiesFromAccountSettings(false)
	require.NoError(t, err)
	assert.Zero(t, second.Created, "第二次不该再建代理")
	assert.Zero(t, second.Linked, "第二次不该再回写（两个账户都已带 proxy_id，应跳过）")
	assert.Greater(t, second.Skipped, first.Skipped)
}
