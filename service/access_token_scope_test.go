// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
)

// 普通用户申请管理员级 scope 时，只保留自己能授予的那部分。
func TestFilterGrantableAccessTokenScopes(t *testing.T) {
	granted, dropped := FilterGrantableAccessTokenScopes(1, common.RoleCommonUser, []string{"profile:read", "option:read"})
	assert.Equal(t, []string{"profile:read"}, granted)
	assert.Equal(t, []string{"option:read"}, dropped)
}
