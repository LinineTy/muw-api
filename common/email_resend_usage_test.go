// @muw-owned
package common

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func withResendAPIBase(t *testing.T, base string) {
	t.Helper()
	original := resendAPIBase
	resendAPIBase = base
	t.Cleanup(func() { resendAPIBase = original })
}

// 额度与域名是设置页「这条通道还能发多少」的唯一来源，字段必须对得上官方返回。
func TestFetchResendUsageAndDomains(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer re_test", r.Header.Get("Authorization"))
		switch r.URL.Path {
		case "/usage":
			_, _ = w.Write([]byte(`{"object":"usage","emails":{"daily":{"used":7,"limit":100,"resets_at":"2026-10-31T23:59:59.999Z"},"monthly":{"used":120,"limit":3000,"resets_at":"2026-11-30T02:25:12.006Z"}},"rate_limit":{"limit":10,"duration":"1000ms"}}`))
		case "/domains":
			_, _ = w.Write([]byte(`{"object":"list","data":[{"name":"example.com","status":"verified","capabilities":{"sending":"enabled","receiving":"enabled"}}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	withResendAPIBase(t, server.URL)

	usage, err := FetchResendUsage("re_test")
	require.NoError(t, err)
	require.Equal(t, 7, usage.DailyUsed)
	require.Equal(t, 100, usage.DailyLimit)
	require.Equal(t, 120, usage.MonthlyUsed)
	require.Equal(t, 3000, usage.MonthlyLimit)
	require.Equal(t, "2026-10-31T23:59:59.999Z", usage.DailyResetsAt)
	require.Equal(t, 10, usage.RateLimit)
	require.Equal(t, "1000ms", usage.RateWindow)

	domains, err := FetchResendDomains("re_test")
	require.NoError(t, err)
	require.Len(t, domains, 1)
	require.Equal(t, "example.com", domains[0].Name)
	require.Equal(t, "verified", domains[0].Status)
	require.True(t, domains[0].Sending)
}

func TestResendReadRejectsEmptyKeyAndSurfacesStatus(t *testing.T) {
	_, err := FetchResendUsage("")
	require.Error(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"API key is invalid"}`))
	}))
	defer server.Close()
	withResendAPIBase(t, server.URL)

	_, err = FetchResendUsage("re_bad")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "re_bad", "错误里不能带密钥")
	require.Contains(t, err.Error(), "401")
}

// 只有发信权限的 Key 会 401：提示要能直接告诉用户该换成有读取权限的 Key。
func TestResendReadExplainsRestrictedKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"statusCode":401,"message":"This API key is restricted to only send emails","name":"restricted_api_key"}`))
	}))
	defer server.Close()
	withResendAPIBase(t, server.URL)

	_, err := FetchResendUsage("re_send_only")
	require.Error(t, err)
	require.Contains(t, err.Error(), "read access")
	require.NotContains(t, err.Error(), "re_send_only", "错误里不能带密钥")
}
