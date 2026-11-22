// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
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

	// 同一用户同一应用重新授权：旧令牌被替换，不能越积越多。
	raw2, token2, err := CreateManagedAccessToken(1, "client-abc", "由 Demo 管理", []string{"profile:read"}, 20)
	require.NoError(t, err)
	replaced, err := FindUserAccessTokenByHash(AccessTokenFingerprint(raw))
	require.NoError(t, err)
	assert.Nil(t, replaced, "重新授权应替换同一应用的旧令牌")
	raw, token = raw2, token2
	var managed int64
	require.NoError(t, db.Model(&UserAccessToken{}).Where("user_id = ? AND client_id = ?", 1, "client-abc").Count(&managed).Error)
	assert.Equal(t, int64(1), managed)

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

// 手工令牌攒满 20 把后，OAuth 应用换令牌仍然要能签发：托管令牌不占这个名额。
func TestManagedAccessTokenIgnoresManualLimit(t *testing.T) {
	prevDB := DB
	t.Cleanup(func() { DB = prevDB })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	DB = db
	require.NoError(t, db.AutoMigrate(&User{}, &UserAccessToken{}))
	require.NoError(t, db.Create(&User{Username: "full", AffCode: "aff-full"}).Error)

	for i := 0; i < 20; i++ {
		suffix, err := common.GenerateRandomCharsKey(43)
		require.NoError(t, err)
		raw := AccessTokenPrefix + suffix
		token := &UserAccessToken{
			Name:      "manual",
			TokenHash: AccessTokenFingerprint(raw),
			TokenHint: AccessTokenHint(raw),
		}
		require.NoError(t, CreateUserAccessToken(1, token, 20))
	}
	_, _, err = CreateManagedAccessToken(1, "client-full", "Full app", []string{"profile:read"}, 20)
	require.NoError(t, err, "手工令牌满额不应拦住 OAuth 托管令牌")
}
