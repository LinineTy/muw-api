// @muw-owned
package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupModelGroupController(t *testing.T) *gorm.DB {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.ChannelModelSetting{},
		&model.ModelGroup{}, &model.ModelGroupModel{}, &model.UserGroupModelGroup{},
		&model.ChannelModelAssignment{}, &model.RateLimit{}))
	prev, prevLog := model.DB, model.LOG_DB
	model.DB, model.LOG_DB = db, db
	t.Cleanup(func() { model.DB, model.LOG_DB = prev, prevLog })
	return db
}

// callJSON 直接调 handler（不经过鉴权中间件），返回 data 字段原文。
func callJSON(t *testing.T, method, body string, handler gin.HandlerFunc, params gin.Params, query string) string {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "/?"+query, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = params
	handler(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var env struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	require.True(t, env.Success, "%s / %s", env.Message, w.Body.String())
	return string(env.Data)
}

func TestModelGroupAdminHandlers(t *testing.T) {
	db := setupModelGroupController(t)

	// 建组
	_ = callJSON(t, "POST", `{"name":"high","display_name":"高优先级","enabled":true}`, AdminSaveModelGroup, nil, "")
	var groups []model.ModelGroup
	require.NoError(t, db.Find(&groups).Error)
	require.Len(t, groups, 1)
	require.Equal(t, "high", groups[0].Name)

	list := callJSON(t, "GET", "", AdminListModelGroups, nil, "")
	require.Contains(t, list, "\"assignment_count\":0")

	// 挂模型
	_ = callJSON(t, "POST", `{"group_id":`+strconv.Itoa(groups[0].Id)+`,"models":["m1","m2","m1"]}`, AdminSaveModelGroupModels, nil, "")
	modelsJSON := callJSON(t, "GET", "", AdminGetModelGroupModels, nil, "group_id="+strconv.Itoa(groups[0].Id))
	require.Equal(t, `[{"model_name":"m1","enabled":true},{"model_name":"m2","enabled":true}]`, modelsJSON)

	// 单条开关：关掉 m2 只改挂载开关，名单还在
	_ = callJSON(t, "POST", `{"group_id":`+strconv.Itoa(groups[0].Id)+`,"model_name":"m2","enabled":false}`, AdminToggleModelGroupModel, nil, "")
	modelsJSON = callJSON(t, "GET", "", AdminGetModelGroupModels, nil, "group_id="+strconv.Itoa(groups[0].Id))
	require.Equal(t, `[{"model_name":"m1","enabled":true},{"model_name":"m2","enabled":false}]`, modelsJSON)

	// 用户组可用模型组
	_ = callJSON(t, "POST", `{"user_group":"tier0","model_group_ids":[`+strconv.Itoa(groups[0].Id)+`]}`, AdminSaveUserGroupModelGroups, nil, "")
	require.Equal(t, "["+strconv.Itoa(groups[0].Id)+"]", callJSON(t, "GET", "", AdminGetUserGroupModelGroups, nil, "user_group=tier0"))

	// 渠道 + 分配 + 单条开关
	require.NoError(t, db.Create(&model.Channel{Id: 3, Name: "official", Key: "sk-3", Group: "high", Models: "m1", Status: 1}).Error)
	require.NoError(t, db.Create(&model.Ability{Group: "high", Model: "m1", ChannelId: 3, Enabled: true}).Error)
	require.NoError(t, model.BackfillModelGroupsFromLegacy(db))

	assignments := callJSON(t, "GET", "", AdminListAssignments, nil, "channel_id=3")
	require.Contains(t, assignments, "\"channel_name\":\"official\"")
	require.Contains(t, assignments, "\"group_name\":\"high\"")

	_ = callJSON(t, "POST", `{"channel_id":3,"group":"high","model":"m1","enabled":false}`, AdminToggleAssignment, nil, "")
	assignments = callJSON(t, "GET", "", AdminListAssignments, nil, "channel_id=3")
	require.Contains(t, assignments, "\"enabled\":false")

	// 还有分配引用时不许删组
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("DELETE", "/", nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(groups[0].Id)}}
	AdminDeleteModelGroup(c)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "还有 1 条渠道分配引用")

	var count int64
	require.NoError(t, db.Model(&model.ModelGroup{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}
