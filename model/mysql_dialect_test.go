// @muw-owned
package model

import (
	"fmt"
	"os"
	"testing"
	"time"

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
	cleanupMySQLCheck(t, db)
	return db
}

// cleanupMySQLCheck 只删本用例造的行（用户名与兑换码名统一带 mysql-dialect- 前缀）。
// 绝不整表清空：这个 DSN 可能指向任何库，DELETE FROM users 会把手滑变成数据事故。
func cleanupMySQLCheck(t *testing.T, db *gorm.DB) {
	t.Helper()
	wipe := func() {
		if err := db.Unscoped().Where("username LIKE ?", "mysql-dialect-%").Delete(&User{}).Error; err != nil {
			t.Logf("cleanup users: %v", err)
		}
		// Unscoped：Redemption 是软删除，普通 Delete 只会把行标成 deleted_at，行还在。
		if err := db.Unscoped().Where("name LIKE ?", "mysql-dialect-%").Delete(&Redemption{}).Error; err != nil {
			t.Logf("cleanup redemptions: %v", err)
		}
	}
	wipe()
	t.Cleanup(wipe)
}

// key 是 MySQL 保留字：查询必须按方言加引号，裸写 `key IN (...)` 会 1064。
func TestMySQLDialectGetRedemptionsByKeys(t *testing.T) {
	db := openMySQLCheck(t)
	// key 列是 char(32)：取纳秒的低位，保证同一毫秒内多次运行也不撞。
	suffix := time.Now().UnixNano() % 1_000_000_000_000
	first := fmt.Sprintf("mdca%d", suffix)
	second := fmt.Sprintf("mdcb%d", suffix)
	require.NoError(t, db.Create(&Redemption{Key: first, Name: "mysql-dialect-k1", Status: 1}).Error)
	require.NoError(t, db.Create(&Redemption{Key: second, Name: "mysql-dialect-k2", Status: 1}).Error)

	rows, err := GetRedemptionsByKeys([]string{first})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "mysql-dialect-k1", rows[0].Name)
}

// MySQL 不允许 UPDATE 的目标表出现在子查询里（1093）：抢占检查要单独查一次。
func TestMySQLDialectUpdateUserApiLabelTx(t *testing.T) {
	db := openMySQLCheck(t)
	first := &User{Username: "mysql-dialect-label-a", AffCode: fmt.Sprintf("mda%d", time.Now().UnixNano()), ApiLabel: "startlbl"}
	require.NoError(t, db.Create(first).Error)
	second := &User{Username: "mysql-dialect-label-b", AffCode: fmt.Sprintf("mdb%d", time.Now().UnixNano()), ApiLabel: "takenlbl"}
	require.NoError(t, db.Create(second).Error)

	require.NoError(t, UpdateUserApiLabelTx(db, first.Id, "newlbl11", "startlbl"))
	var got User
	require.NoError(t, db.Select("api_label").Where("id = ?", first.Id).First(&got).Error)
	require.Equal(t, "newlbl11", got.ApiLabel)

	require.Error(t, UpdateUserApiLabelTx(db, first.Id, "takenlbl", "newlbl11"))
	require.Error(t, UpdateUserApiLabelTx(db, first.Id, "otherlbl", "startlbl"))

	require.NoError(t, UpdateUserApiLabelTx(db, first.Id, "", "newlbl11"))
	require.NoError(t, db.Select("api_label").Where("id = ?", first.Id).First(&got).Error)
	require.Equal(t, "", got.ApiLabel)
}
