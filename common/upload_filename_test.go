// @muw-owned
package common

import (
	"strings"
	"testing"
)

func TestUploadSlug(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"maintainer", "maintainer"},
		{"XiaoMu", "maintainer"},
		{"  xiao  mu  ", "xiao-mu"},
		{"暮离", "user"},
		{"root_2026", "root-2026"},
		{"a.b.c", "a-b-c"},
		{"", "user"},
		{"!!!", "user"},
		{"aaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaaaaaa"},
	}
	for _, tc := range tests {
		if got := uploadSlug(tc.in); got != tc.want {
			t.Errorf("uploadSlug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildUploadFilename(t *testing.T) {
	name := BuildUploadFilename("Avatar", "XiaoMu", 7, ".PNG")
	if !strings.HasPrefix(name, "avatar-maintainer-7-") {
		t.Fatalf("unexpected prefix: %s", name)
	}
	if !strings.HasSuffix(name, ".png") {
		t.Fatalf("unexpected suffix: %s", name)
	}
	// <feature>-<slug>-<id>-YYYYMMDD-HHMMSS-mmm.<ext>
	parts := strings.Split(strings.TrimSuffix(name, ".png"), "-")
	if len(parts) != 6 {
		t.Fatalf("expected 6 dash-separated parts, got %d: %s", len(parts), name)
	}
	if len(parts[3]) != 8 || len(parts[4]) != 6 || len(parts[5]) != 3 {
		t.Fatalf("unexpected timestamp segment: %s", name)
	}
}

func TestBuildUploadFilenameFallsBackToBin(t *testing.T) {
	if got := BuildUploadFilename("file", "root", 1, ""); !strings.HasSuffix(got, ".bin") {
		t.Fatalf("expected .bin fallback, got %s", got)
	}
}

// 公开可访问的上传不传用户名：文件名里不许出现账号名（图床/文件区的 URL 是公开的）。
func TestBuildUploadFilenameOmitsUsernameWhenEmpty(t *testing.T) {
	got := BuildUploadFilename("image", "", 42, "png")
	parts := strings.Split(strings.TrimSuffix(got, ".png"), "-")
	if len(parts) != 5 {
		t.Fatalf("expected 5 parts (feature-id-YYYYMMDD-HHMMSS-ms), got %d: %s", len(parts), got)
	}
	if parts[0] != "image" || parts[1] != "42" {
		t.Fatalf("unexpected name: %s", got)
	}
	if strings.Contains(got, "user") {
		t.Fatalf("filename must not carry a username placeholder: %s", got)
	}
}
