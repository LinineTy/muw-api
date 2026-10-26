/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package controller

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // register GIF decoder for format detection
	_ "image/jpeg" // register JPEG decoder for format detection
	_ "image/png"  // register PNG decoder for format detection
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const maxAvatarSize = 5 << 20 // 5MB

// avatarExtByFormat maps image.Decode's format name to a stable file extension.
var avatarExtByFormat = map[string]string{
	"png":  "png",
	"jpeg": "jpg",
	"gif":  "gif",
}

// UploadAvatar accepts a multipart image (field "file"), validates it, stores it
// under <PrivateUploadDir>/avatars/ and records the URL on the user row. Every upload
// gets a fresh filename so a re-upload is visible immediately instead of being
// masked by the browser cache; the avatar is marked as custom so a later OAuth
// login no longer overwrites it.
//
// 落盘名统一按 `<功能>-<时间戳>-<随机串>.<ext>`（common.BuildUploadFilename）：
// 不带用户名也不带用户 ID（头像 URL 只有本人能取，但归属同样不该编进文件名），
// 8 位随机串是「猜不到」的全部依据，时间戳只是给运维 ls 排序用。
func UploadAvatar(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		common.ApiErrorMsg(c, "无效的用户")
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		common.ApiErrorMsg(c, "缺少文件字段")
		return
	}
	if fileHeader.Size > maxAvatarSize {
		common.ApiErrorMsg(c, "头像文件不能超过 5MB")
		return
	}

	src, err := fileHeader.Open()
	if err != nil {
		common.ApiErrorMsg(c, "无法读取上传文件")
		return
	}
	defer src.Close()

	data, err := io.ReadAll(io.LimitReader(src, maxAvatarSize+1))
	if err != nil {
		common.ApiErrorMsg(c, "无法读取上传文件")
		return
	}
	if len(data) > maxAvatarSize {
		common.ApiErrorMsg(c, "头像文件不能超过 5MB")
		return
	}

	// Decode to verify it is a real image and to learn the format.
	_, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		common.ApiErrorMsg(c, "头像必须是 PNG/JPEG/GIF 图片")
		return
	}
	ext, ok := avatarExtByFormat[format]
	if !ok {
		common.ApiErrorMsg(c, "头像必须是 PNG/JPEG/GIF 图片")
		return
	}

	avatarDir := avatarStorageDir()
	if err := os.MkdirAll(avatarDir, 0o755); err != nil {
		common.SysError(fmt.Sprintf("failed to create avatar dir: %s", err.Error()))
		common.ApiErrorMsg(c, "存储目录不可写")
		return
	}

	// 落盘名是 `<avatar>-<时间戳>-<随机串>.<ext>`：不带用户 ID/用户名，归属只认 users.avatar。
	filename := common.UniqueUploadPath(avatarDir, common.BuildUploadFilename("avatar", ext))
	if err := os.WriteFile(filepath.Join(avatarDir, filename), data, 0o644); err != nil {
		common.SysError(fmt.Sprintf("failed to write avatar file: %s", err.Error()))
		common.ApiErrorMsg(c, "头像保存失败")
		return
	}

	// 头像只给本人看：路径里不带用户 id（取的是会话用户自己的那张），
	// ?v= 是落盘名，既做缓存版本号，也是取图接口核对「这家的是不是这张」的依据。
	// 归属不靠文件名：接口只认 users.avatar 这一行写了什么。
	previousAvatar := ""
	if user, err := model.GetUserById(userID, false); err == nil && user != nil {
		previousAvatar = user.Avatar
	}
	url := "/api/user/avatar?v=" + url.QueryEscape(filename)
	if err := model.DB.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"avatar":        url,
		"avatar_custom": true,
	}).Error; err != nil {
		common.SysError(fmt.Sprintf("failed to persist avatar for user %d: %s", userID, err.Error()))
		common.ApiErrorMsg(c, "头像保存失败")
		return
	}

	// 旧头像清理：只删更新前这一行指向的那张（上一版按前缀 glob 清，会误删别人同前缀的文件）。
	removePreviousAvatar(avatarDir, previousAvatar, filename)

	common.ApiSuccess(c, gin.H{"url": url})
}
