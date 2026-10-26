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

// localAvatarFilename 从 `users.avatar` 里取出本机落盘名；外链、空值、或任何带路径
// 分量的取值一律返回空（只接受裸文件名，挡目录穿越）。
//
// ⚠️ 归属只认「库里这一行写了什么」，不解析文件名里的任何片段：文件名只是随机串，
// 它不携带身份，也就不存在"解析错了就取到别人的图"这种失效模式。
func localAvatarFilename(avatar string) string {
	avatar = strings.TrimSpace(avatar)
	if !strings.HasPrefix(avatar, "/api/user/avatar?") {
		return ""
	}
	_, value, ok := strings.Cut(avatar, "?v=")
	if !ok {
		return ""
	}
	name, err := url.QueryUnescape(value)
	if err != nil {
		return ""
	}
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\\`) {
		return ""
	}
	return name
}

// removePreviousAvatar 删掉这个用户上一张头像（按更新前的 `users.avatar` 定位），
// 新文件与旧文件同一张时不删。
func removePreviousAvatar(dir, previousAvatar, keep string) {
	name := localAvatarFilename(previousAvatar)
	if name == "" || name == keep {
		return
	}
	path := filepath.Join(dir, name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		common.SysError("failed to remove previous avatar " + path + ": " + err.Error())
	}
}

// GetSelfAvatar 返回当前登录用户自己的头像。
//
// 三种取值：
//   - 空 → 404（前端渲染首字母兜底）；
//   - http(s) 外链（第三方登录带回来的）→ 302 跳过去；
//   - `/api/user/avatar?v=<落盘名>` → 只认**当前用户这一行里记录的那个文件名**，
//     客户端传别的名字一律当没有。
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
	expected := localAvatarFilename(avatar)
	if expected == "" {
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
