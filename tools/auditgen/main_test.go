// @muw-owned
package main

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// 后端加了动作却忘了跑生成器时，这条直接红 —— 否则前端的类型约束就是一纸空文。
func TestGeneratedFileIsUpToDate(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	list, err := actions(root)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(list)
	want := render(dedupe(list))
	got, err := os.ReadFile(filepath.Join(root, outFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s is stale; run `go run ./tools/auditgen`", outFile)
	}
}

// 同一批动作被生成两次时必须稳定，避免 CI 与本地反复出现无意义 diff。
func TestRenderIsStable(t *testing.T) {
	list := []string{"b.one", "a.two"}
	if render(list) == render([]string{"a.two", "b.one"}) {
		t.Fatal("render must follow the given order; callers sort first")
	}
	sorted := []string{"a.two", "b.one"}
	if render(sorted) != render(sorted) {
		t.Fatal("render is not deterministic")
	}
}
