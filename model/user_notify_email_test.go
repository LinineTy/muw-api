// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 存量库走"跳过 AutoMigrate"路径，三列只能靠 ensureUserNotifyEmailColumns 补，且必须幂等。
func TestEnsureUserNotifyEmailColumnsIsIdempotent(t *testing.T) {
	prevDB := DB
	t.Cleanup(func() { DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db

	require.NoError(t, db.Exec("CREATE TABLE users (id integer primary key)").Error)
	require.False(t, db.Migrator().HasColumn(&User{}, "NotifyEmail"), "干净起点：列不存在")
	require.NoError(t, ensureUserNotifyEmailColumns(db))
	require.NoError(t, ensureUserNotifyEmailColumns(db), "重复执行必须幂等")
	for _, field := range []string{"NotifyEmail", "NotifyEmailSource", "NotifyEmailUpdatedAt"} {
		assert.True(t, db.Migrator().HasColumn(&User{}, field), field)
	}
}

func TestSetUserNotifyEmailAndFallback(t *testing.T) {
	prevDB := DB
	t.Cleanup(func() { DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db
	require.NoError(t, db.AutoMigrate(&User{}))

	user := &User{Username: "notify-email-user", Email: "real@example.com", AffCode: "aff-notify-1"}
	require.NoError(t, db.Create(user).Error)

	assert.Equal(t, "real@example.com", user.NotificationEmail(), "没有隐私邮箱时回落账户邮箱")

	require.NoError(t, SetUserNotifyEmail(user.Id, " Relay@PrivateRelay.Linux.DO ", "linuxdo"))
	var stored User
	require.NoError(t, db.First(&stored, user.Id).Error)
	assert.Equal(t, "relay@privaterelay.linux.do", stored.NotifyEmail, "大小写归一")
	assert.Equal(t, "linuxdo", stored.NotifyEmailSource)
	assert.NotZero(t, stored.NotifyEmailUpdatedAt)
	assert.Equal(t, "relay@privaterelay.linux.do", stored.NotificationEmail())

	require.NoError(t, SetUserNotifyEmail(0, "x@y.z", "linuxdo"), "无用户时静默跳过")
}
