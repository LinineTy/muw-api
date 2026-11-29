package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 2026-10-22 抓的真实响应（go 档，刚跑过一次小请求）。
const openDesignUsageFixture = `{
  "workspaceId": "mpxzlzttjhmkn5kij232o8lt",
  "generatedAt": "2026-10-22T14:23:43.128Z",
  "eligible": true,
  "tier": "go",
  "windows": [
    {"policyId":"p1","durationSeconds":18000,"resetMode":"anchored_recurring",
     "usedCredits":"1","limitCredits":"50000","remainingCredits":"49999",
     "windowStart":"2026-10-22T13:44:44.000Z","resetsAt":"2026-10-22T18:44:44.000Z"},
    {"policyId":"p2","durationSeconds":604800,"resetMode":"anchored_recurring",
     "usedCredits":"1","limitCredits":"150000","remainingCredits":"149999",
     "windowStart":"2026-10-22T13:44:44.000Z","resetsAt":"2026-10-29T13:44:44.000Z"}
  ]}`

// 请求形状：workspace 路径、会话 Cookie（浏览器同形的原始编码值）、workspace 头。
func TestQueryCodingPlanOpenDesignAtShapesRequest(t *testing.T) {
	InitHttpClient() // 单测环境 httpClient 未由服务启动初始化
	var gotPath, gotCookie, gotWorkspace string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotCookie = r.Header.Get("Cookie")
		gotWorkspace = r.Header.Get("x-vela-workspace-id")
		_, _ = io.WriteString(w, openDesignUsageFixture)
	}))
	defer srv.Close()

	// token 里带 URL 编码的 %2F / %3D —— 必须原样发出去，不能再编码一次。
	quota, err := queryCodingPlanOpenDesignAt(context.Background(), srv.URL, "aBcD.token%2Fpart%3D|ws_123")
	require.NoError(t, err)
	require.NotNil(t, quota)

	assert.Equal(t, "/api/v1/workspaces/ws_123/billing/coding-plan-usage", gotPath)
	assert.Equal(t, "__Secure-better-auth.session_token=aBcD.token%2Fpart%3D", gotCookie)
	assert.Equal(t, "ws_123", gotWorkspace)

	assert.True(t, quota.Success)
	assert.Equal(t, "go", quota.Level)
	require.Len(t, quota.Tiers, 2)

	fiveHour := quota.Tiers[0]
	assert.Equal(t, CodingPlanTierFiveHour, fiveHour.Name)
	assert.InDelta(t, 0.002, fiveHour.Utilization, 1e-9) // 1 / 50000
	assert.InDelta(t, 50000, fiveHour.Limit, 1e-9)
	assert.InDelta(t, 49999, fiveHour.Remaining, 1e-9)
	require.NotNil(t, fiveHour.ResetsAt)
	assert.Equal(t, "2026-10-22T18:44:44.000Z", *fiveHour.ResetsAt)

	weekly := quota.Tiers[1]
	assert.Equal(t, CodingPlanTierWeeklyLimit, weekly.Name)
	assert.InDelta(t, 150000, weekly.Limit, 1e-9)
	require.NotNil(t, weekly.ResetsAt)
	assert.Equal(t, "2026-10-29T13:44:44.000Z", *weekly.ResetsAt)
}

// 会话过期是最常见的失败：要给可读的原因，而不是空响应。
func TestQueryCodingPlanOpenDesignAtSessionExpired(t *testing.T) {
	InitHttpClient()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"unauthenticated"}`)
	}))
	defer srv.Close()

	quota, err := queryCodingPlanOpenDesignAt(context.Background(), srv.URL, "tok|ws")
	require.NoError(t, err)
	require.NotNil(t, quota)
	assert.False(t, quota.Success)
	assert.Contains(t, quota.Error, "session may have expired")
}

// key 形态错了要在本地就报出来，别去撞接口。
func TestQueryCodingPlanOpenDesignAtRejectsMalformedCredential(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = io.WriteString(w, openDesignUsageFixture)
	}))
	defer srv.Close()

	quota, err := queryCodingPlanOpenDesignAt(context.Background(), srv.URL, "only-a-token")
	require.NoError(t, err)
	require.NotNil(t, quota)
	assert.False(t, quota.Success)
	assert.True(t, strings.Contains(quota.Error, "|"), "错误里要说明 key 的格式")
	assert.False(t, called, "格式不对时不应发请求")
}

func TestOpenDesignTierName(t *testing.T) {
	assert.Equal(t, CodingPlanTierFiveHour, openDesignTierName(18000))
	assert.Equal(t, CodingPlanTierDailyLimit, openDesignTierName(86400))
	assert.Equal(t, CodingPlanTierWeeklyLimit, openDesignTierName(604800))
	assert.Equal(t, CodingPlanTierMonthlyLimit, openDesignTierName(2592000))
	assert.Equal(t, CodingPlanTierCustom, openDesignTierName(3600))
}

// 「授权」探测：只给 token 时后端要把 workspace 补出来，并带回账号与到期时间。
func TestProbeOpenDesignAtFillsWorkspaceAndSession(t *testing.T) {
	InitHttpClient()
	var usageCookie, usageWorkspace string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/auth/get-session":
			_, _ = io.WriteString(w, `{"session":{"expiresAt":"2026-10-29T13:30:47.847Z"},
				"user":{"name":"ptnxh","email":"user@example.com"}}`)
		case r.URL.Path == "/api/v1/workspaces/current":
			_, _ = io.WriteString(w, `{"workspaceId":"ws_from_session"}`)
		case strings.HasSuffix(r.URL.Path, "/billing/coding-plan-usage"):
			usageCookie = r.Header.Get("Cookie")
			usageWorkspace = r.Header.Get("x-vela-workspace-id")
			_, _ = io.WriteString(w, openDesignUsageFixture)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	probe, err := probeOpenDesignAt(context.Background(), srv.URL, "raw-token")
	require.NoError(t, err)
	require.NotNil(t, probe)
	assert.True(t, probe.Success)
	assert.Equal(t, "raw-token|ws_from_session", probe.Credential)
	assert.Equal(t, "ws_from_session", probe.WorkspaceID)
	assert.Equal(t, "user@example.com", probe.Account)
	require.NotNil(t, probe.SessionExpiresAt)
	assert.Equal(t, "2026-10-29T13:30:47.847Z", *probe.SessionExpiresAt)
	assert.Equal(t, "go", probe.Level)
	require.NotNil(t, probe.Quota)
	require.Len(t, probe.Quota.Tiers, 2)
	assert.Equal(t, "__Secure-better-auth.session_token=raw-token", usageCookie)
	assert.Equal(t, "ws_from_session", usageWorkspace)
}

// 会话失效要在探测阶段就说清楚，不要等到用户保存完才报错。
func TestProbeOpenDesignAtRejectsExpiredSession(t *testing.T) {
	InitHttpClient()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/get-session" {
			_, _ = io.WriteString(w, `{"session":null,"user":null}`)
			return
		}
		t.Fatalf("must not continue after an invalid session (%s)", r.URL.Path)
	}))
	defer srv.Close()

	probe, err := probeOpenDesignAt(context.Background(), srv.URL, "stale-token")
	require.NoError(t, err)
	require.NotNil(t, probe)
	assert.False(t, probe.Success)
	assert.Contains(t, probe.Error, "invalid or expired")
}
