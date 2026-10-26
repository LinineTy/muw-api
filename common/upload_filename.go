// @muw-owned
package common

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// uploadSlugMaxLen 限制功能名片段长度：文件名要给人看，太长反而难认。
	uploadSlugMaxLen = 20
	// uploadTimestampLayout 精确到毫秒，方便运维按时间排文件。
	uploadTimestampLayout = "20060102-150405-000"
	// uploadTokenBytes 文件名里随机串的长度来源（4 字节 = 8 位十六进制）。
	uploadTokenBytes = 4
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

// BuildUploadFilename 按 `<功能>-<时间戳>-<随机串>.<扩展名>` 生成落盘文件名。
//
// 文件名只承担「唯一 + 猜不到」，**不承载身份**：
//   - 归属关系一律看表（图床/附件看 `image_assets.uploader_id`，头像看 `users.avatar`，
//     背景图看 option `BackgroundImage`）。把用户 ID 编进文件名既是冗余，也会诱导出
//     「解析文件名来判断这张属于谁」这类脆弱逻辑（头像取图接口曾靠 `avatar-<uid>-`
//     前缀鉴权，正是这种错）；
//   - 时间戳只是给运维 `ls` 排序用；4 字节随机串保证同一毫秒内也不会撞名。
//
// ext 不带点；空扩展名回落成 bin（文件区可能收无扩展名的文件）。
func BuildUploadFilename(feature, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext == "" {
		ext = "bin"
	}
	return uploadSlug(feature) + "-" + time.Now().Format(uploadTimestampLayout) +
		"-" + uploadRandomToken() + "." + uploadSlug(ext)
}

// uploadRandomToken 返回 4 字节加密随机的十六进制串（8 位）。
func uploadRandomToken() string {
	var b [uploadTokenBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		// rand 失败极罕见；退化成纳秒时间片，仍然不重名（只是不再是加密随机）。
		return strconv.FormatInt(time.Now().UnixNano()&0xffffffff, 16)
	}
	return hex.EncodeToString(b[:])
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
