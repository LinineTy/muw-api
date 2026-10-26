// @muw-owned
package common

import (
	"regexp"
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

// 落盘名 = <功能>-<时间戳>-<随机串>.<扩展名>：不带用户名、不带用户 ID。
func TestBuildUploadFilename(t *testing.T) {
	name := BuildUploadFilename("Avatar", ".PNG")
	if !regexp.MustCompile(`^avatar-\d{8}-\d{6}-\d{3}-[0-9a-f]{8}\.png$`).MatchString(name) {
		t.Fatalf("unexpected name: %s", name)
	}
	if strings.Contains(name, "-7-") {
		t.Fatalf("filename must not carry a user id: %s", name)
	}
}

func TestBuildUploadFilenameFallsBackToBin(t *testing.T) {
	if got := BuildUploadFilename("file", ""); !strings.HasSuffix(got, ".bin") {
		t.Fatalf("expected .bin fallback, got %s", got)
	}
}

// 随机串是防撞名与防猜的全部依据：同一毫秒连续生成也必须互不相同。
func TestBuildUploadFilenameIsUniqueWithinSameMillisecond(t *testing.T) {
	seen := make(map[string]struct{}, 200)
	for i := 0; i < 200; i++ {
		name := BuildUploadFilename("image", "png")
		if _, dup := seen[name]; dup {
			t.Fatalf("duplicate name generated: %s", name)
		}
		seen[name] = struct{}{}
	}
}

// 随机串只含小写十六进制（大小写不敏感的文件系统下也不会撞名）。
func TestBuildUploadFilenameTokenIsHex(t *testing.T) {
	name := BuildUploadFilename("bg", "jpg")
	token := strings.Split(strings.TrimSuffix(name, ".jpg"), "-")
	last := token[len(token)-1]
	if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(last) {
		t.Fatalf("unexpected token %q in %s", last, name)
	}
}
