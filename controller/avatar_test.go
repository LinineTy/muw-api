// @muw-owned
package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAvatarTestEnv(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	originalDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	t.Cleanup(func() { model.DB = originalDB })

	originalPrivate := common.PrivateUploadDir
	common.PrivateUploadDir = t.TempDir()
	t.Cleanup(func() { common.PrivateUploadDir = originalPrivate })
	return db
}

func serveAvatar(t *testing.T, userID int, query string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/avatar"+query, nil)
	ctx.Set("id", userID)
	GetSelfAvatar(ctx)
	return rec
}

// 私有目录里的头像按会话身份取；路径里没有用户 id，换个用户查不到别人的。
func TestGetSelfAvatarServesOnlyOwnFile(t *testing.T) {
	db := setupAvatarTestEnv(t)

	dir := filepath.Join(common.PrivateUploadDir, "avatars")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	mine := "avatar-7-20261026-120000-000.png"
	others := "avatar-8-20261026-120000-000.png"
	payload := testAvatarPNG(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, mine), payload, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, others), payload, 0o644))

	require.NoError(t, db.Create(&model.User{
		Id: 7, Username: "seven", AffCode: "aff7", Avatar: "/api/user/avatar?v=" + url.QueryEscape(mine),
	}).Error)
	require.NoError(t, db.Create(&model.User{
		Id: 8, Username: "eight", AffCode: "aff8", Avatar: "/api/user/avatar?v=" + url.QueryEscape(others),
	}).Error)

	rec := serveAvatar(t, 7, "?v="+url.QueryEscape(mine))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, payload, rec.Body.Bytes())
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	assert.Contains(t, rec.Header().Get("Cache-Control"), "private")

	// 拿别人的文件名来取：记录里不是这张 ⇒ 404
	rec = serveAvatar(t, 7, "?v="+url.QueryEscape(others))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

// 没有头像 / 会话无效时给 404，不泄露任何信息。
func TestGetSelfAvatarMissingCases(t *testing.T) {
	db := setupAvatarTestEnv(t)
	require.NoError(t, db.Create(&model.User{Id: 9, Username: "nine", AffCode: "aff9"}).Error)

	assert.Equal(t, http.StatusNotFound, serveAvatar(t, 9, "").Code)
	assert.Equal(t, http.StatusUnauthorized, serveAvatar(t, 0, "").Code)
	assert.Equal(t, http.StatusNotFound, serveAvatar(t, 12345, "").Code)
}

// 第三方登录带回来的 http 头像：302 跳过去，不从本地读。
func TestGetSelfAvatarRedirectsExternalURL(t *testing.T) {
	db := setupAvatarTestEnv(t)
	require.NoError(t, db.Create(&model.User{
		Id: 11, Username: "eleven", AffCode: "aff11", Avatar: "https://example.com/a.png",
	}).Error)

	rec := serveAvatar(t, 11, "")
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "https://example.com/a.png", rec.Header().Get("Location"))
}
