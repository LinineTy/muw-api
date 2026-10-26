// @muw-owned
package controller

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// maxAttachmentSize 文件区单文件上限。文件区不做内容校验，只限大小；
// 真正拿到文件需要登录（见 DownloadAttachment 的路由鉴权）。
const maxAttachmentSize = 200 << 20 // 200MB

// UploadAttachment 接收 multipart 文件（字段 "file"），不做内容校验，
// 原样落到 <PrivateUploadDir>/files/，并写元数据行（kind=file）。
// 仅 root 可调用（路由层鉴权）。
func UploadAttachment(c *gin.Context) {
	uploaderID := c.GetInt("id")
	if uploaderID <= 0 {
		common.ApiErrorMsg(c, "无效的用户")
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		common.ApiErrorMsg(c, "缺少文件字段")
		return
	}
	if fileHeader.Size > maxAttachmentSize {
		common.ApiErrorMsg(c, "文件不能超过 200MB")
		return
	}
	if fileHeader.Size == 0 {
		common.ApiErrorMsg(c, "文件为空")
		return
	}

	name := filepath.Base(fileHeader.Filename)
	if runes := []rune(name); len(runes) > 255 {
		name = string(runes[:255])
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))

	src, err := fileHeader.Open()
	if err != nil {
		common.ApiErrorMsg(c, "无法读取上传文件")
		return
	}
	defer src.Close()

	dir := attachmentDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		common.SysError("failed to create attachment dir: " + err.Error())
		common.ApiErrorMsg(c, "存储目录不可写")
		return
	}

	// 同一毫秒连传两次同名文件时追加序号，别把上一份覆盖掉（os.Create 会截断）。
	filename := common.UniqueUploadPath(dir, common.BuildUploadFilename("file", "", uploaderID, ext))
	path := filepath.Join(dir, filename)
	out, err := os.Create(path)
	if err != nil {
		common.SysError("failed to create attachment file: " + err.Error())
		common.ApiErrorMsg(c, "文件保存失败")
		return
	}
	written, copyErr := io.Copy(out, io.LimitReader(src, maxAttachmentSize+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(path)
		common.SysError("failed to write attachment file: " + fmt.Sprint(copyErr, closeErr))
		common.ApiErrorMsg(c, "文件保存失败")
		return
	}
	if written > maxAttachmentSize {
		_ = os.Remove(path)
		common.ApiErrorMsg(c, "文件不能超过 200MB")
		return
	}

	asset := &model.ImageAsset{
		Name:       name,
		Filename:   filename,
		Kind:       model.AssetKindFile,
		Ext:        ext,
		Size:       written,
		UploaderId: uploaderID,
	}
	if err := model.InsertImageAsset(asset); err != nil {
		_ = os.Remove(path)
		common.SysError("failed to record attachment: " + err.Error())
		common.ApiErrorMsg(c, "文件保存失败")
		return
	}

	common.ApiSuccess(c, gin.H{"id": asset.Id, "url": imageURL(asset), "name": asset.Name})
}

// ListAttachments 返回文件区条目（最新在前）。
func ListAttachments(c *gin.Context) {
	assets, err := model.GetImageAssetsByKind(model.AssetKindFile)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, toAssetItems(assets))
}

// DownloadAttachment 下载文件区的文件。路由层挂了 UserAuth：未登录一律拒绝，
// 这就是文件区与图床（公开静态目录）的关键差别。
func DownloadAttachment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的文件 ID")
		return
	}
	asset, err := model.GetImageAssetById(id)
	if err != nil || asset.EffectiveKind() != model.AssetKindFile {
		common.ApiErrorMsg(c, "文件不存在")
		return
	}

	path := filepath.Join(attachmentDir(), asset.StoredFilename())
	if _, err := os.Stat(path); err != nil {
		common.ApiErrorMsg(c, "文件不存在")
		return
	}

	name := asset.Name
	if name == "" {
		name = asset.StoredFilename()
	}
	c.FileAttachment(path, name)
}

// DeleteAttachment 软删文件记录并尽力删除磁盘文件。
func DeleteAttachment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的文件 ID")
		return
	}
	asset, err := model.GetImageAssetById(id)
	if err != nil || asset.EffectiveKind() != model.AssetKindFile {
		common.ApiErrorMsg(c, "文件不存在")
		return
	}
	if err := model.DeleteImageAssetById(id); err != nil {
		common.ApiError(c, err)
		return
	}
	removeAssetFile(asset)
	common.ApiSuccess(c, nil)
}
