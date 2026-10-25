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
	"os"
	"path/filepath"
	"strings"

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
// under <UploadDir>/avatar/ and records the URL on the user row. Every upload
// gets a fresh filename so a re-upload is visible immediately instead of being
// masked by the browser cache; the avatar is marked as custom so a later OAuth
// login no longer overwrites it.
//
// 落盘名统一按 `<功能>-<用户名>-<用户ID>-<时间戳>.<ext>`（common.BuildUploadFilename），
// 一眼能看出是谁什么时候传的，也不会像 1.webm 那样被猜到后反复拉取。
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

	avatarDir := filepath.Join(common.UploadDir, "avatar")
	if err := os.MkdirAll(avatarDir, 0o755); err != nil {
		common.SysError(fmt.Sprintf("failed to create avatar dir: %s", err.Error()))
		common.ApiErrorMsg(c, "存储目录不可写")
		return
	}

	// 记住旧头像：新图写成功后只删这一张，不再按前缀扫目录。
	previousAvatar := ""
	if user, err := model.GetUserById(userID, false); err == nil && user != nil {
		previousAvatar = user.Avatar
	}

	filename := common.UniqueUploadPath(avatarDir, common.BuildUploadFilename("avatar", uploaderName(userID), userID, ext))
	if err := os.WriteFile(filepath.Join(avatarDir, filename), data, 0o644); err != nil {
		common.SysError(fmt.Sprintf("failed to write avatar file: %s", err.Error()))
		common.ApiErrorMsg(c, "头像保存失败")
		return
	}

	url := "/uploads/avatar/" + filename
	if err := model.DB.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"avatar":        url,
		"avatar_custom": true,
	}).Error; err != nil {
		common.SysError(fmt.Sprintf("failed to persist avatar for user %d: %s", userID, err.Error()))
		common.ApiErrorMsg(c, "头像保存失败")
		return
	}

	// 旧头像清理：只处理 /uploads/avatar/ 下的，且不误删刚写的这张。
	if strings.HasPrefix(previousAvatar, "/uploads/avatar/") {
		oldName := filepath.Base(previousAvatar)
		if oldName != "" && oldName != filename {
			oldPath := filepath.Join(avatarDir, oldName)
			if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
				common.SysError(fmt.Sprintf("failed to remove previous avatar %s: %s", oldPath, err.Error()))
			}
		}
	}

	common.ApiSuccess(c, gin.H{"url": url})
}
