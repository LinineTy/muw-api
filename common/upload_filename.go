// @muw-owned
package common

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// uploadSlugMaxLen 限制用户名片段长度：文件名要给人看，太长反而难认。
	uploadSlugMaxLen = 20
	// uploadTimestampLayout 精确到毫秒：同一用户同一功能连点两次也不会撞名。
	uploadTimestampLayout = "20060102-150405-000"
)

// uploadSlug 把任意文本压成文件名安全的小写片段：只留 a-z0-9，
// 其它字符（含中文、空格、标点）折叠成单个连字符。
func uploadSlug(raw string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
			continue
		}
		pendingDash = true
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > uploadSlugMaxLen {
		slug = strings.Trim(slug[:uploadSlugMaxLen], "-")
	}
	if slug == "" {
		return "user"
	}
	return slug
}

// BuildUploadFilename 按 `<功能>-<用户ID>-<时间戳>.<扩展名>` 生成落盘文件名；
// username 非空时插在功能与用户ID之间（`<功能>-<用户名>-<用户ID>-<时间戳>.<ext>`）。
//
// ⚠️ 公开可访问的上传（图床媒体、文件区、背景图、头像的 URL 都会出现在页面或接口里）
// 一律传空 username：文件名带用户名等于把账号（尤其管理员）暴露给任何看到 URL 的人。
// 需要人肉辨认时看用户ID即可，时间戳仍然保证不撞名、也仍然猜不到。
//
// ext 不带点；空扩展名回落成 bin（文件区可能收无扩展名的文件）。
func BuildUploadFilename(feature, username string, userID int, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	parts := []string{uploadSlug(feature)}
	if strings.TrimSpace(username) != "" {
		parts = append(parts, uploadSlug(username))
	}
	parts = append(parts, strconv.Itoa(userID), time.Now().Format(uploadTimestampLayout))
	if ext == "" {
		ext = "bin"
	}
	return strings.Join(parts, "-") + "." + uploadSlug(ext)
}

// UniqueUploadPath 在 dir 下为 filename 找一个不重名的落盘名：
// 同一毫秒连传两次时按 -2、-3 … 追加序号，避免互相覆盖。
func UniqueUploadPath(dir, filename string) string {
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	candidate := filename
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	return filename
}
