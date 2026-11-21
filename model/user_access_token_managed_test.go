// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestManagedAccessTokenLifecycle(t *testing.T) {
	prevDB := DB
	t.Cleanup(func() { DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db
	require.NoError(t, db.AutoMigrate(&User{}, &UserAccessToken{}))
	require.NoError(t, db.Create(&User{Username: "managed-user", AffCode: "aff-managed"}).Error)

	raw, token, err := CreateManagedAccessToken(1, "client-abc", "由 Demo 管理", []string{"profile:read", "wallet:read"}, 20)
	require.NoError(t, err)
	assert.Contains(t, raw, AccessTokenPrefix)
	assert.Equal(t, "client-abc", token.ClientId)
	assert.Equal(t, int64(0), token.ExpiresAt, "托管令牌不过期")
	assert.Equal(t, []string{"profile:read", "wallet:read"}, token.GetScopes())

	found, err := FindUserAccessTokenByHash(AccessTokenFingerprint(raw))
	require.NoError(t, err)
	assert.Equal(t, token.Id, found.Id)

	// 只删该用户的：先给同应用另一个用户造一把
	require.NoError(t, db.Create(&User{Username: "other", AffCode: "aff-other"}).Error)
	_, other, err := CreateManagedAccessToken(2, "client-abc", "由 Demo 管理", []string{"profile:read"}, 20)
	require.NoError(t, err)

	deleted, err := DeleteManagedAccessTokens(1, "client-abc")
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	gone, err := FindUserAccessTokenByHash(AccessTokenFingerprint(raw))
	require.NoError(t, err)
	assert.Nil(t, gone, "该用户的托管令牌应已删除")
	kept, err := FindUserAccessTokenByHash(other.TokenHash)
	require.NoError(t, err)
	assert.NotNil(t, kept, "别的用户不受影响")
}
