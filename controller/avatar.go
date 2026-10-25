// @muw-owned
package controller

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// 头像属于私有内容：目录在 PrivateUploadDir 下，没有静态路由，只能经这里取，
// 而且只取**当前会话用户自己的**那张 —— 路径里没有用户 id，构造不出越权请求。

// avatarStorageDir 头像落盘目录（私有）。
func avatarStorageDir() string {
	return filepath.Join(common.PrivateUploadDir, "avatars")
}

// avatarFilePrefix 单个用户头像的文件名前缀：`avatar-<uid>-`。
func avatarFilePrefix(userID int) string {
	return "avatar-" + strconv.Itoa(userID) + "-"
}

// removeOtherAvatars 清掉该用户除 keep 之外的历史头像文件。
func removeOtherAvatars(dir string, userID int, keep string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefix := avatarFilePrefix(userID)
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == keep || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			common.SysError("failed to remove previous avatar " + path + ": " + err.Error())
		}
	}
}

// GetSelfAvatar 返回当前登录用户自己的头像。
//
// 三种取值：
//   - 空 → 404（前端渲染首字母兜底）；
//   - http(s) 外链（第三方登录带回来的）→ 302 跳过去；
//   - `/api/user/avatar?v=<落盘名>` → 校验文件名确实属于当前用户后从私有目录读出。
func GetSelfAvatar(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	user, err := model.GetUserById(userID, false)
	if err != nil || user == nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	avatar := strings.TrimSpace(user.Avatar)
	if avatar == "" {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if strings.HasPrefix(avatar, "http://") || strings.HasPrefix(avatar, "https://") {
		c.Redirect(http.StatusFound, avatar)
		return
	}

	// 只认自己那条记录里的落盘名；客户端传别的名字一律当没有。
	expected := ""
	if _, value, ok := strings.Cut(avatar, "?v="); ok {
		if decoded, err := url.QueryUnescape(value); err == nil {
			expected = decoded
		}
	}
	if expected == "" || !strings.HasPrefix(expected, avatarFilePrefix(userID)) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if requested := c.Query("v"); requested != "" && requested != expected {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	data, err := os.ReadFile(filepath.Join(avatarStorageDir(), expected))
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	// 文件名带版本（落盘名里含毫秒时间戳），换头像即换地址 ⇒ 可以长缓存；只允许私有缓存。
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("Content-Type", avatarContentType(data))
	c.Status(http.StatusOK)
	_, _ = c.Writer.Write(data)
}

// avatarContentType 按图片真实格式给 Content-Type，不按扩展名猜。
func avatarContentType(data []byte) string {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "application/octet-stream"
	}
	switch format {
	case "png":
		return "image/png"
	case "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
