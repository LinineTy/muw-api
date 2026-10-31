// @muw-owned
package middleware_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/router"

	"github.com/gin-gonic/gin"
)

// 所有写方法的路由都要么登记进 common.AuditRouteActions，要么在
// middleware/audit_route_allowlist.txt 里显式说明"不需要兜底审计"。
// 新增一条管理写接口却两处都没动时，这条测试直接红 —— 不用等生产日志里出现
// "has no registered action"、审计列表里露出 "POST /api/xxx"。
//
// 更新白名单：UPDATE_AUDIT_ALLOWLIST=1 go test ./middleware -run TestEveryWriteRouteIsAccountedFor
const allowlistFile = "audit_route_allowlist.txt"

func writeRoutes(t *testing.T) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router.SetRouter(engine, router.WebAssets{})

	var out []string
	for _, r := range engine.Routes() {
		switch r.Method {
		case "POST", "PUT", "PATCH", "DELETE":
		default:
			continue
		}
		if !strings.HasPrefix(r.Path, "/api/") {
			continue
		}
		out = append(out, r.Method+" "+r.Path)
	}
	sort.Strings(out)
	return out
}

func readAllowlist(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".", allowlistFile))
	if err != nil {
		t.Fatalf("read %s: %v", allowlistFile, err)
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		set[line] = true
	}
	return set
}

func TestEveryWriteRouteIsAccountedFor(t *testing.T) {
	routes := writeRoutes(t)
	allow := readAllowlist(t)

	var unaccounted []string
	for _, route := range routes {
		if _, ok := common.AuditRouteActions[route]; ok {
			continue
		}
		if allow[route] {
			continue
		}
		unaccounted = append(unaccounted, route)
	}

	if os.Getenv("UPDATE_AUDIT_ALLOWLIST") == "1" {
		var b strings.Builder
		b.WriteString("# 写接口里不需要中间件兜底审计的路由（白名单）。\n")
		b.WriteString("# 更新：UPDATE_AUDIT_ALLOWLIST=1 go test ./middleware -run TestEveryWriteRouteIsAccountedFor\n")
		b.WriteString("#\n")
		b.WriteString("# 这些路由要么在 handler 里手动埋点（recordManageAudit / token 审计），\n")
		b.WriteString("# 要么是用户自助接口、中间件兜底根本不会经过。新增条目请一并写明原因。\n")
		var lines []string
		for _, route := range routes {
			if _, ok := common.AuditRouteActions[route]; ok {
				continue
			}
			lines = append(lines, route)
		}
		for _, line := range lines {
			b.WriteString(line + "\n")
		}
		if err := os.WriteFile(allowlistFile, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("allowlist rewritten with %d routes", len(lines))
		return
	}

	if len(unaccounted) > 0 {
		t.Fatalf("%d write route(s) have neither an audit action nor an allowlist entry:\n  %s\n"+
			"register them in common/audit_routes.go (plus a template) or list them in %s",
			len(unaccounted), strings.Join(unaccounted, "\n  "), allowlistFile)
	}

	// 白名单里的老路由被删/改名后也要清掉，否则它会掩盖新加的同名路由。
	known := map[string]bool{}
	for _, route := range routes {
		known[route] = true
	}
	var stale []string
	for route := range allow {
		if !known[route] {
			stale = append(stale, route)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		t.Fatalf("%d allowlist entr(ies) no longer exist:\n  %s", len(stale), strings.Join(stale, "\n  "))
	}
}
