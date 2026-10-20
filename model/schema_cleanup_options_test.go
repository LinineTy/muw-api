// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationDropDeadOptions(t *testing.T) {
	db := openSchemaMigrationTestDB(t)
	require.NoError(t, db.Exec("CREATE TABLE `options` (`key` varchar(64) PRIMARY KEY, value text)").Error)
	require.NoError(t, db.Exec("INSERT INTO `options` (`key`, value) VALUES ('checkin_setting.enabled','true')").Error)
	require.NoError(t, db.Exec("INSERT INTO `options` (`key`, value) VALUES ('DisplayTokenStatEnabled','true')").Error)

	require.NoError(t, migrationDropDeadOptions(db))

	var n int64
	require.NoError(t, db.Table("options").Where("`key` = ?", "checkin_setting.enabled").Count(&n).Error)
	require.EqualValues(t, 0, n, "死键应已删除")
	require.NoError(t, db.Table("options").Where("`key` = ?", "DisplayTokenStatEnabled").Count(&n).Error)
	require.EqualValues(t, 1, n, "在用键不该被删")

	require.NoError(t, migrationDropDeadOptions(db))
}
