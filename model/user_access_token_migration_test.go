// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestEnsureUserAccessTokenTableCreatesAndIsIdempotent 守住存量库的升级路径：
// 已是最新 schema 版本的库走"跳过 AutoMigrate"分支，user_access_tokens 只能靠
// ensureUserAccessTokenTable 补建。回归背景：该表上线时漏补，存量库启动后报
// "no such table: user_access_tokens"。
func TestEnsureUserAccessTokenTableCreatesAndIsIdempotent(t *testing.T) {
	prevDB := DB
	t.Cleanup(func() { DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db

	require.False(t, db.Migrator().HasTable(&UserAccessToken{}), "干净起点：表不存在")
	require.NoError(t, ensureUserAccessTokenTable(db))
	require.NoError(t, ensureUserAccessTokenTable(db), "重复执行必须幂等")
	assert.True(t, db.Migrator().HasTable(&UserAccessToken{}), "缺表")

	// 约束抽查：token_hash 唯一（同一哈希不得落两行）。
	require.NoError(t, db.Create(&UserAccessToken{UserId: 1, TokenHash: "hash-a"}).Error)
	assert.Error(t, db.Create(&UserAccessToken{UserId: 2, TokenHash: "hash-a"}).Error, "token_hash 必须唯一")
}
