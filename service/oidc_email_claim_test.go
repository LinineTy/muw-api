// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// LinuxDO 账号把隐私中继地址存在 NotifyEmail 上，email scope 必须回落到它，
// 否则申请了 email 的第三方应用拿到空地址。
func TestOIDCFillProfileClaimsUsesNotificationEmail(t *testing.T) {
	claims := oidcIDTokenClaims{}
	user := &model.User{Username: "linuxdo", Email: "", NotifyEmail: "abc@privaterelay.linux.do"}
	oidcFillProfileClaims(&claims, user, []string{OIDCScopeEmail}, false)

	assert.Equal(t, "abc@privaterelay.linux.do", claims.Email)
	require.NotNil(t, claims.EmailVerified)
	assert.True(t, *claims.EmailVerified)
}
