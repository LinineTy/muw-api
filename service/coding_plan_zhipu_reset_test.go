package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
)

const zhipuResetListFixture = `{"code":200,"msg":"Operation successful","success":true,"data":{
  "customerId":42911744816137777,
  "targetType":"PERSONAL",
  "lastFiveHourResetTime":"2026-09-05 19:32:06",
  "lastWeekResetTime":null,
  "fiveHourResets":[
    {"recordId":9,"grantType":"GLOBAL","expireTime":"2027-01-05 23:59:59","available":true},
    {"recordId":6,"grantType":"GLOBAL","expireTime":"2026-12-22 23:59:59","available":true},
    {"recordId":7,"grantType":"GLOBAL","expireTime":"2026-12-22 23:59:59","available":false}
  ],
  "weekResets":[
    {"recordId":31,"grantType":"PROMO","expireTime":"2026-11-30 23:59:59","available":true}
  ]}}`

// 断言智谱的调用形状：路径、裸 Authorization（不带 Bearer）、Accept-Language。
func mustZhipuAuth(t *testing.T, r *http.Request, wantKey string) {
	t.Helper()
	if got := r.Header.Get("Authorization"); got != wantKey {
		t.Fatalf("Authorization = %q, want bare key %q", got, wantKey)
	}
	if got := r.Header.Get("Accept-Language"); got != "en-US,en" {
		t.Fatalf("Accept-Language = %q", got)
	}
}

func TestQueryZhipuResetsAtParsesAndFilters(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path + "?" + r.URL.RawQuery
		mustZhipuAuth(t, r, "sk-test")
		_, _ = io.WriteString(w, zhipuResetListFixture)
	}))
	defer srv.Close()

	resets, err := queryZhipuResetsAt(context.Background(), srv.URL, "sk-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/api/biz/customer-package-reset/list?targetType=PERSONAL" {
		t.Fatalf("path = %q", gotPath)
	}
	// available=false 的那张要被过滤掉
	if len(resets.FiveHour) != 2 {
		t.Fatalf("five hour cards = %d, want 2 (%+v)", len(resets.FiveHour), resets.FiveHour)
	}
	// 按过期时间升序：先过期的在前
	if resets.FiveHour[0].ID != "6" || resets.FiveHour[1].ID != "9" {
		t.Fatalf("order = %+v, want 6 then 9", resets.FiveHour)
	}
	// 北京时间 → RFC3339(+08:00)
	if resets.FiveHour[0].ExpiresAt != "2026-12-22T23:59:59+08:00" {
		t.Fatalf("expires_at = %q", resets.FiveHour[0].ExpiresAt)
	}
	if resets.FiveHour[0].GrantType != "GLOBAL" {
		t.Fatalf("grant_type = %q", resets.FiveHour[0].GrantType)
	}
	if len(resets.Week) != 1 || resets.Week[0].GrantType != "PROMO" {
		t.Fatalf("week cards = %+v", resets.Week)
	}
	if resets.LastFiveHourUsedAt == nil || *resets.LastFiveHourUsedAt != "2026-09-05T19:32:06+08:00" {
		t.Fatalf("last five hour used at = %v", resets.LastFiveHourUsedAt)
	}
	if resets.LastWeekUsedAt != nil {
		t.Fatalf("last week used at should be nil, got %v", *resets.LastWeekUsedAt)
	}
}

func TestQueryZhipuResetsAtAuthFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"unauthenticated"}`)
	}))
	defer srv.Close()

	if _, err := queryZhipuResetsAt(context.Background(), srv.URL, "sk-bad"); err == nil {
		t.Fatal("expected auth error, got nil")
	}
}

func TestQueryZhipuResetsAtBusinessFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":500,"success":false,"msg":"no coding plan"}`)
	}))
	defer srv.Close()

	_, err := queryZhipuResetsAt(context.Background(), srv.URL, "sk-test")
	if err == nil || !strings.Contains(err.Error(), "no coding plan") {
		t.Fatalf("err = %v", err)
	}
}

// 用卡：先查持仓命中 recordId 再 POST，body 字段与厂商口径一致（recordId 保持数字形态）。
func TestApplyCodingPlanResetAtUsesOneCard(t *testing.T) {
	var useBody map[string]any
	listCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mustZhipuAuth(t, r, "sk-test")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/biz/customer-package-reset/list":
			listCalls++
			if listCalls == 1 {
				_, _ = io.WriteString(w, zhipuResetListFixture)
				return
			}
			// 用完之后回读：只剩那张 9
			_, _ = io.WriteString(w, `{"code":200,"success":true,"data":{"fiveHourResets":[
				{"recordId":9,"grantType":"GLOBAL","expireTime":"2027-01-05 23:59:59","available":true}],
				"weekResets":[]}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/biz/customer-package-reset/use":
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &useBody); err != nil {
				t.Fatalf("bad body: %s", raw)
			}
			_, _ = io.WriteString(w, `{"code":200,"success":true,"msg":"ok"}`)
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	resets, err := applyCodingPlanResetAt(context.Background(), srv.URL, "sk-test", CodingPlanResetFiveHour, "6")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if useBody["targetType"] != "PERSONAL" {
		t.Fatalf("targetType = %v", useBody["targetType"])
	}
	if useBody["resetType"] != "FIVE_HOUR" {
		t.Fatalf("resetType = %v", useBody["resetType"])
	}
	if useBody["grantType"] != "GLOBAL" {
		t.Fatalf("grantType = %v", useBody["grantType"])
	}
	if _, ok := useBody["requestId"].(string); !ok || useBody["requestId"] == "" {
		t.Fatalf("requestId missing: %v", useBody["requestId"])
	}
	// recordId 必须保持数字形态（厂商侧是数字）；这里命中不到就说明被转成了字符串
	if v, ok := useBody["recordId"].(float64); !ok || v != 6 {
		t.Fatalf("recordId = %#v, want 6 as number", useBody["recordId"])
	}
	if len(resets.FiveHour) != 1 || resets.FiveHour[0].ID != "9" {
		t.Fatalf("resets after use = %+v", resets.FiveHour)
	}
}

func TestApplyCodingPlanResetAtRejectsUnknownCard(t *testing.T) {
	posted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
		}
		_, _ = io.WriteString(w, zhipuResetListFixture)
	}))
	defer srv.Close()

	if _, err := applyCodingPlanResetAt(context.Background(), srv.URL, "sk-test", CodingPlanResetFiveHour, "999"); err == nil {
		t.Fatal("expected error for unknown card")
	}
	if posted {
		t.Fatal("must not spend a card when the id is not in the current holdings")
	}
}

func TestApplyCodingPlanResetUnsupportedProvider(t *testing.T) {
	if _, err := ApplyCodingPlanReset(context.Background(), CodingPlanProviderKimi, "k", "", CodingPlanResetFiveHour, "1"); err == nil {
		t.Fatal("expected unsupported provider error")
	}
}

// 余量查询要顺带带上重置卡；重置卡接口挂了不能让余量整张变红。
func TestQueryCodingPlanZhipuAtAttachesResets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/monitor/usage/quota/limit":
			_, _ = io.WriteString(w, `{"success":true,"data":{"level":"lite","limits":[
				{"type":"TOKENS_LIMIT","unit":3,"percentage":40,"nextResetTime":1788298442224},
				{"type":"TOKENS_LIMIT","unit":6,"percentage":80,"nextResetTime":1788298442224}]}}`)
		case "/api/biz/customer-package-reset/list":
			_, _ = io.WriteString(w, zhipuResetListFixture)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	quota, err := queryCodingPlanZhipuAt(context.Background(), srv.URL, "sk-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !quota.Success || len(quota.Tiers) != 2 {
		t.Fatalf("quota = %+v", quota)
	}
	if quota.Resets == nil || len(quota.Resets.FiveHour) != 2 {
		t.Fatalf("resets not attached: %+v", quota.Resets)
	}
}

func TestQueryCodingPlanZhipuAtSurvivesResetEndpointFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/biz/customer-package-reset/list" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "boom")
			return
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{"level":"lite","limits":[
			{"type":"TOKENS_LIMIT","unit":3,"percentage":40,"nextResetTime":1788298442224}]}}`)
	}))
	defer srv.Close()

	quota, err := queryCodingPlanZhipuAt(context.Background(), srv.URL, "sk-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !quota.Success || len(quota.Tiers) != 1 {
		t.Fatalf("quota should stay healthy: %+v", quota)
	}
	if quota.Resets != nil {
		t.Fatalf("resets should be omitted on failure: %+v", quota.Resets)
	}
}

func TestZhipuResetTypeCode(t *testing.T) {
	cases := map[CodingPlanResetType]struct {
		code string
		ok   bool
	}{
		CodingPlanResetFiveHour: {"FIVE_HOUR", true},
		CodingPlanResetWeek:     {"WEEK", true},
		"bogus":                 {"", false},
	}
	for in, want := range cases {
		got, ok := zhipuResetTypeCode(in)
		if got != want.code || ok != want.ok {
			t.Fatalf("%q → (%q,%v), want (%q,%v)", in, got, ok, want.code, want.ok)
		}
	}
}

var _ = dto.CodingPlanResets{}
