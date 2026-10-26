// @muw-owned
package controller

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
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
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func testAvatarPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	return buf.Bytes()
}

func TestUploadAvatarStoresEveryUploadUnderAFreshName(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalDB := model.DB
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.AutoMigrate(&model.User{}))
	model.DB = database
	t.Cleanup(func() { model.DB = originalDB })

	originalUploadDir := common.UploadDir
	originalPrivateDir := common.PrivateUploadDir
	common.UploadDir = t.TempDir()
	common.PrivateUploadDir = t.TempDir()
	t.Cleanup(func() {
		common.UploadDir = originalUploadDir
		common.PrivateUploadDir = originalPrivateDir
	})

	require.NoError(t, database.Create(&model.User{Id: 7, Username: "avatar-user"}).Error)

	pngData := testAvatarPNG(t)
	upload := func() string {
		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("file", "avatar.png")
		require.NoError(t, err)
		_, err = part.Write(pngData)
		require.NoError(t, err)
		require.NoError(t, writer.Close())

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/avatar", body)
		ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
		ctx.Set("id", 7)

		UploadAvatar(ctx)

		var payload struct {
			Success bool `json:"success"`
			Data    struct {
				Url string `json:"url"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
		require.True(t, payload.Success, "上传应成功，响应：%s", recorder.Body.String())
		return payload.Data.Url
	}

	first := upload()
	second := upload()

	assert.NotEqual(t, first, second, "同一后缀再次上传也必须换新地址，否则浏览器一直显示缓存的旧图")

	// 头像落私有目录，公开目录里不该再有 avatar。
	entries, err := os.ReadDir(filepath.Join(common.PrivateUploadDir, "avatars"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "旧头像文件应被清理，只留当前这一张")
	_, err = os.Stat(filepath.Join(common.UploadDir, "avatar"))
	assert.True(t, os.IsNotExist(err), "公开目录里不应再有 avatar")

	// 地址是"取自己的头像"，不带用户 id，带落盘名做版本号；
	// 落盘名是 <avatar>-<时间戳>-<随机串>，不带用户 ID（归属只认 users.avatar）。
	assert.True(t, strings.HasPrefix(first, "/api/user/avatar?v=avatar-"), first)
	assert.NotContains(t, first, "-7-", "头像文件名里不该出现用户 ID")
}
