// @muw-owned
package model

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 方言回归用例：需要真实 MySQL 才能暴露的写法差异（保留字、UPDATE 目标表子查询）。
// 默认跳过；本地或临时容器里设 MUW_MYSQL_DSN 才跑：
//
//	MUW_MYSQL_DSN='root:pw@tcp(127.0.0.1:3306)/t?charset=utf8mb4&parseTime=True&loc=Local' \
//	    go test ./model -run TestMySQLDialect -count=1
func openMySQLCheck(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("MUW_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MUW_MYSQL_DSN not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })
	require.NoError(t, db.AutoMigrate(&User{}, &Redemption{}))
	db.Exec("DELETE FROM redemptions")
	db.Exec("DELETE FROM users")
	return db
}

// key 是 MySQL 保留字：查询必须按方言加引号，裸写 `key IN (...)` 会 1064。
func TestMySQLDialectGetRedemptionsByKeys(t *testing.T) {
	db := openMySQLCheck(t)
	require.NoError(t, db.Create(&Redemption{Key: "aaaa1111bbbb2222cccc3333dddd4444", Name: "k1", Status: 1}).Error)
	require.NoError(t, db.Create(&Redemption{Key: "eeee5555ffff6666gggg7777hhhh8888", Name: "k2", Status: 1}).Error)

	rows, err := GetRedemptionsByKeys([]string{"aaaa1111bbbb2222cccc3333dddd4444"})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "k1", rows[0].Name)
}

// MySQL 不允许 UPDATE 的目标表出现在子查询里（1093）：抢占检查要单独查一次。
func TestMySQLDialectUpdateUserApiLabelTx(t *testing.T) {
	db := openMySQLCheck(t)
	require.NoError(t, db.Create(&User{Id: 9101, Username: "mysql-label-a", AffCode: "affm1", ApiLabel: "startlbl"}).Error)
	require.NoError(t, db.Create(&User{Id: 9102, Username: "mysql-label-b", AffCode: "affm2", ApiLabel: "takenlbl"}).Error)

	require.NoError(t, UpdateUserApiLabelTx(db, 9101, "newlbl11", "startlbl"))
	var got User
	require.NoError(t, db.Select("api_label").Where("id = ?", 9101).First(&got).Error)
	require.Equal(t, "newlbl11", got.ApiLabel)

	require.Error(t, UpdateUserApiLabelTx(db, 9101, "takenlbl", "newlbl11"))
	require.Error(t, UpdateUserApiLabelTx(db, 9101, "otherlbl", "startlbl"))

	require.NoError(t, UpdateUserApiLabelTx(db, 9101, "", "newlbl11"))
	require.NoError(t, db.Select("api_label").Where("id = ?", 9101).First(&got).Error)
	require.Equal(t, "", got.ApiLabel)
}
