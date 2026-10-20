// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationDropDeadTables(t *testing.T) {
	db := openSchemaMigrationTestDB(t)

	require.NoError(t, db.Exec(`CREATE TABLE channel_test_records_bak_0831 (
		id integer PRIMARY KEY,
		channel_id integer,
		model_name text)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO channel_test_records_bak_0831 (id, channel_id, model_name) VALUES (1, 10, 'gpt-4o')`).Error)
	// 正式表必须活着
	require.NoError(t, db.Exec(`CREATE TABLE channel_test_records (id integer PRIMARY KEY)`).Error)

	require.NoError(t, migrationDropDeadTables(db))

	require.False(t, db.Migrator().HasTable("channel_test_records_bak_0831"), "备份表应已删除")
	require.True(t, db.Migrator().HasTable("channel_test_records"), "正式表不该被删")

	// 幂等：再跑一次不报错
	require.NoError(t, migrationDropDeadTables(db))
}
