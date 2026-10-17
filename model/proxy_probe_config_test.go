// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 存量库补列：探测配置三列在老结构上不存在，ensureProxyTable 之后要都在。
func TestEnsureProxyTableAddsProbeConfigColumns(t *testing.T) {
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

	newColumns := []string{"probe_method", "probe_sources", "probe_results"}
	for _, column := range newColumns {
		require.False(t, legacy.Migrator().HasColumn(&Proxy{}, column), "前提：老结构没有 "+column)
	}

	require.NoError(t, ensureProxyTable(legacy))

	for _, column := range newColumns {
		assert.True(t, legacy.Migrator().HasColumn(&Proxy{}, column), "补列后应该有 "+column)
	}
}
