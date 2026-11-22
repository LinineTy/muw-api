// @muw-owned
package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Connect 的 userinfo 会带一个 @privaterelay.linux.do 隐私中继地址，
// 登录与刷新都要把它原样带出来，供站外通知使用。
func TestLinuxDOUserInfoParsesPrivacyEmail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"username":"neo","name":"Neo","trust_level":3,"active":true,"email":"a1b2@privaterelay.linux.do"}`))
	}))
	defer server.Close()

	t.Setenv("LINUX_DO_USER_ENDPOINT", server.URL+"/api/user")

	provider := &LinuxDOProvider{}
	user, err := provider.GetUserInfoForRefresh(context.Background(), &OAuthToken{AccessToken: "access-1", TokenType: "bearer"})
	require.NoError(t, err)
	assert.Equal(t, "42", user.ProviderUserID)
	assert.Equal(t, "a1b2@privaterelay.linux.do", user.Email)
}
