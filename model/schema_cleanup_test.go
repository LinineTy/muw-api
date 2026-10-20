// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationDropDeadColumns(t *testing.T) {
	db := openSchemaMigrationTestDB(t)

	require.NoError(t, db.Exec(`CREATE TABLE channels (
		id integer PRIMARY KEY,
		key text,
		coding_plan_provider text,
		coding_plan_key text,
		coding_plan_auto_control integer,
		coding_plan_disable_threshold integer,
		coding_plan_enable_threshold integer,
		disable_keywords text,
		disable_status_codes text)`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE oidc_consents (id integer PRIMARY KEY, silent integer, scopes text)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO channels (id, key, coding_plan_key, disable_keywords) VALUES (1, 'sk-live', 'cp-key', 'banned')`).Error)

	require.NoError(t, migrationDropDeadColumns(db))

	for _, c := range deadColumns {
		ok, err := columnExistsRaw(db, c.Table, c.Column)
		require.NoError(t, err)
		require.False(t, ok, "%s.%s 应已删除", c.Table, c.Column)
	}

	// 保留列与数据不受影响
	ok, err := columnExistsRaw(db, "channels", "key")
	require.NoError(t, err)
	require.True(t, ok, "channels.key 不该被删")
	var n int64
	require.NoError(t, db.Table("channels").Count(&n).Error)
	require.EqualValues(t, 1, n)
	var key string
	require.NoError(t, db.Raw("SELECT key FROM channels WHERE id = 1").Scan(&key).Error)
	require.Equal(t, "sk-live", key)

	// 幂等：再跑一次不报错、不再改动
	require.NoError(t, migrationDropDeadColumns(db))
}

func TestMigrationDropDeadColumnsSkipsMissingTables(t *testing.T) {
	db := openSchemaMigrationTestDB(t)
	require.NoError(t, migrationDropDeadColumns(db))
}
