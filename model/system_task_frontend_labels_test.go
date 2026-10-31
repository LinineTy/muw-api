// @muw-owned
package model

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 系统任务类型必须在前端有名字：漏了的话任务队列里显示的是原始 type 码
// （notify_digest 就是这么露过一次），历史筛选里也选不到。
//
// 这条测试把「后端常量」与「前端 SYSTEM_TASK_TYPE_LABEL」对起来，
// 任一边多一条少一条都红。
func TestSystemTaskTypesHaveFrontendLabels(t *testing.T) {
	backend, err := taskTypeConstants()
	if err != nil {
		t.Fatal(err)
	}
	if len(backend) == 0 {
		t.Fatal("no SystemTaskType* constants found")
	}

	labelsFile := filepath.Join("..", "web-next", "src", "features", "system-info", "constants.ts")
	raw, err := os.ReadFile(labelsFile)
	if err != nil {
		t.Fatal(err)
	}
	block := string(raw)
	if i := strings.Index(block, "SYSTEM_TASK_TYPE_LABEL"); i >= 0 {
		block = block[i:]
	}
	labels := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*'?([a-z0-9_]+)'?:\s*'`).FindAllStringSubmatch(block, -1) {
		labels[m[1]] = true
	}

	var missing []string
	for _, typ := range backend {
		if !labels[typ] {
			missing = append(missing, typ)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("system task types without a frontend label: %v (add them to %s)", missing, labelsFile)
	}

	known := map[string]bool{}
	for _, typ := range backend {
		known[typ] = true
	}
	var stale []string
	for label := range labels {
		if !known[label] && strings.Contains(label, "_") {
			stale = append(stale, label)
		}
	}
	if len(stale) > 0 {
		t.Fatalf("frontend task labels without a backend type: %v", stale)
	}
}

// taskTypeConstants 读本包源码里的 SystemTaskType* 常量值。
func taskTypeConstants() ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "system_task.go", nil, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "SystemTaskType") || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
		}
	}
	return out, nil
}
