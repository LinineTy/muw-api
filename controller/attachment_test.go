// @muw-owned
package controller

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAttachmentTestEnv(t *testing.T) string {
	t.Helper()
	setupImageTestDB(t)
	privateDir := t.TempDir()
	originalPrivate := common.PrivateUploadDir
	common.PrivateUploadDir = privateDir
	t.Cleanup(func() { common.PrivateUploadDir = originalPrivate })
	return privateDir
}

func newAttachmentTestEngine() *gin.Engine {
	router := gin.New()
	router.POST("/upload", func(c *gin.Context) {
		c.Set("id", 100)
		UploadAttachment(c)
	})
	router.GET("/list", ListAttachments)
	router.GET("/download/:id", DownloadAttachment)
	router.DELETE("/delete/:id", DeleteAttachment)
	return router
}

func uploadTestFile(t *testing.T, router *gin.Engine, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	fw, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = fw.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// 文件区不做内容校验：任意二进制都能进，落私有目录，落盘名与媒体同一规则（时间戳 + 随机串）。
func TestUploadAttachmentAcceptsArbitraryFile(t *testing.T) {
	privateDir := setupAttachmentTestEnv(t)
	router := newAttachmentTestEngine()

	payload := []byte("PK\x03\x04 not-an-image at all")
	rec := uploadTestFile(t, router, "notes.zip", payload)
	require.Equal(t, http.StatusOK, rec.Code)

	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	require.True(t, env.Success, rec.Body.String())

	var data struct {
		Id   int    `json:"id"`
		Url  string `json:"url"`
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &data))
	assert.Equal(t, "notes.zip", data.Name)
	assert.Equal(t, "/api/files/1/download", data.Url)

	asset, err := model.GetImageAssetById(data.Id)
	require.NoError(t, err)
	assert.Equal(t, model.AssetKindFile, asset.Kind)
	assert.Regexp(t, `^file-\d{8}-\d{6}-\d{3}-[0-9a-f]{8}\.zip$`, asset.Filename,
		"落盘名是 <功能>-<时间戳>-<随机串>，不带用户 ID")
	assert.True(t, strings.HasSuffix(asset.Filename, ".zip"), asset.Filename)

	// 落私有目录，而不是公开的 /uploads/。
	stored, err := os.ReadFile(filepath.Join(privateDir, "files", asset.Filename))
	require.NoError(t, err)
	assert.Equal(t, payload, stored)
	assert.NoFileExists(t, filepath.Join(common.UploadDir, "images", asset.Filename))
}

// 文件区的条目不出现在图床列表里。
func TestListImagesExcludesAttachments(t *testing.T) {
	setupAttachmentTestEnv(t)
	router := newImageTestEngine()
	attachmentRouter := newAttachmentTestEngine()

	uploadTestImage(t, router, "hero.png", testPNGBytes(t))
	uploadTestFile(t, attachmentRouter, "notes.txt", []byte("hello"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/list", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	var items []struct {
		Id   int    `json:"id"`
		Kind string `json:"kind"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &items))
	require.Len(t, items, 1)
	assert.Equal(t, model.AssetKindMedia, items[0].Kind)
}

func TestDownloadAttachmentStreamsOriginalName(t *testing.T) {
	setupAttachmentTestEnv(t)
	router := newAttachmentTestEngine()

	payload := []byte("attachment-body")
	require.Equal(t, http.StatusOK, uploadTestFile(t, router, "报告.txt", payload).Code)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/download/1", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, payload, rec.Body.Bytes())
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment")
}

func TestDeleteAttachmentRemovesFile(t *testing.T) {
	privateDir := setupAttachmentTestEnv(t)
	router := newAttachmentTestEngine()

	uploadTestFile(t, router, "notes.txt", []byte("bye"))
	asset, err := model.GetImageAssetById(1)
	require.NoError(t, err)
	path := filepath.Join(privateDir, "files", asset.Filename)
	require.FileExists(t, path)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/delete/1", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NoFileExists(t, path)
}
