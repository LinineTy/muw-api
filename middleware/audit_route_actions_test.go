// @muw-owned
package middleware

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
)

// 审计兜底表（common.AuditRouteActions）里的每个 action 都必须在 common 里有英文模板，
// 否则这条记录只能显示 "METHOD route"——列表里看不出做了什么，前端也就无从翻译。
// 新增管理接口时忘了登记 action / 忘了写模板，这条用例会直接拦下来。
func TestEveryFallbackAuditActionHasContentTemplate(t *testing.T) {
	for route, action := range common.AuditRouteActions {
		assert.NotEmpty(t, action, route)
		assert.True(t, common.HasAuditContentTemplate(action), "route %s -> action %s has no content template", route, action)
	}
}

// 兜底表的键必须是 "METHOD /api/..." 形态：中间件用 method + c.FullPath() 精确匹配，
// 少个前导斜杠或拼错方法名都会静默退化成 "METHOD route"。
func TestAuditRouteActionKeysAreWellFormed(t *testing.T) {
	for route := range common.AuditRouteActions {
		method, path, ok := strings.Cut(route, " ")
		assert.True(t, ok, route)
		assert.Contains(t, []string{"POST", "PUT", "PATCH", "DELETE"}, method, route)
		assert.True(t, strings.HasPrefix(path, "/api/"), route)
	}
}
