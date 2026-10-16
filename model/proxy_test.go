// @muw-owned
package model

import (
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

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

// 存量库上的补列：老库的 proxies 表没有 last_probe_ms，ensureProxyTable 必须把它补上 ——
// 存量库走「已最新版本则跳过 AutoMigrate」的路径，漏补列就是线上 no such column / 1364 那类事故
// （2026-10-17 建出口 1364 就是同一类：只在真环境才暴露）。
func TestEnsureProxyTableAddsLateColumns(t *testing.T) {
	legacy, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, legacy.Exec(`CREATE TABLE proxies (
		id integer PRIMARY KEY AUTOINCREMENT,
		name varchar(64) NOT NULL DEFAULT '',
		type varchar(16) NOT NULL DEFAULT 'http',
		host varchar(255) NOT NULL DEFAULT '',
		port integer NOT NULL DEFAULT 0,
		username varchar(255) NOT NULL DEFAULT '',
		password varchar(255) NOT NULL DEFAULT '',
		enabled numeric NOT NULL DEFAULT true,
		remark varchar(255) NOT NULL DEFAULT '',
		last_probe_at bigint NOT NULL DEFAULT 0,
		last_probe_ok numeric NOT NULL DEFAULT false,
		last_error varchar(255) NOT NULL DEFAULT '',
		fail_streak integer NOT NULL DEFAULT 0,
		created_at bigint NOT NULL DEFAULT 0,
		updated_at bigint NOT NULL DEFAULT 0
	)`).Error)
	require.False(t, legacy.Migrator().HasColumn(&Proxy{}, "last_probe_ms"), "前提：老结构没有这列")

	require.NoError(t, ensureProxyTable(legacy))
	for _, column := range []string{"last_probe_ms", "last_connect_ok", "last_connect_ms"} {
		require.True(t, legacy.Migrator().HasColumn(&Proxy{}, column), "老库要补上 %s", column)
	}
}
