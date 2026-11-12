package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 回归：注册邀请码是纯门禁、不携带额度，后台必须能建出来（曾经 AddRedemption 把 quota
// 归零后交给要求 quota>0 的 Insert()，导致建邀请码必失败）。
func TestAddRedemptionCreatesInviteCodeWithZeroQuota(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}, &model.RedemptionUse{}))

	recorder := performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"invite-batch","quota":0,"count":1,"type":2,"max_uses":1}`)
	assert.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())

	var code model.Redemption
	require.NoError(t, db.Where("name = ?", "invite-batch").First(&code).Error)
	assert.Equal(t, common.RedemptionCodeTypeInvite, code.Type)
	assert.Equal(t, 0, code.Quota, "邀请码不携带额度")
	assert.NotEmpty(t, code.Key)

	// 充值码仍必须携带正额度。
	recorder = performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"topup-batch","quota":0,"count":1,"type":1}`)
	assert.Contains(t, recorder.Body.String(), `"success":false`)
	var topupCount int64
	require.NoError(t, db.Model(&model.Redemption{}).Where("name = ?", "topup-batch").Count(&topupCount).Error)
	assert.Equal(t, int64(0), topupCount)
}

// 回归：编辑邀请码（改名称/有效期）不能被充值码的额度校验拦住，也不能被改写额度。
func TestUpdateRedemptionKeepsInviteCodeQuotaZero(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}, &model.RedemptionUse{}))

	code := model.Redemption{
		Name: "invite-edit", Key: "40000000000000000000000000000001",
		Status: common.RedemptionCodeStatusEnabled, Type: common.RedemptionCodeTypeInvite,
		MaxUses: 1, Quota: 0, CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, db.Create(&code).Error)

	recorder := performRedemptionRequest(t, http.MethodPut, fmt.Sprintf("/api/redemption/%d", code.Id),
		fmt.Sprintf(`{"id":%d,"name":"invite-edited","quota":0,"expired_time":0}`, code.Id))
	assert.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())

	var updated model.Redemption
	require.NoError(t, db.First(&updated, code.Id).Error)
	assert.Equal(t, "invite-edited", updated.Name)
	assert.Equal(t, 0, updated.Quota)
}

// 专属码一人一份：建码时明确传 max_uses>1 直接拒绝（不再由服务端悄悄改小），=1 时正常建出来。
func TestAddRedemptionAssignedCodeMustBeSingleUse(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}, &model.RedemptionUse{}))

	recorder := performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"assigned-multi","quota":100,"count":1,"type":1,"max_uses":3,"assigned_user_id":42}`)
	assert.Contains(t, recorder.Body.String(), `"success":false`, recorder.Body.String())
	var count int64
	require.NoError(t, db.Model(&model.Redemption{}).Where("name = ?", "assigned-multi").Count(&count).Error)
	assert.Zero(t, count, "口径不对的请求不该落库")

	recorder = performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"assigned-single","quota":100,"count":1,"type":1,"max_uses":1,"assigned_user_id":42}`)
	assert.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())

	var code model.Redemption
	require.NoError(t, db.Where("name = ?", "assigned-single").First(&code).Error)
	assert.Equal(t, 42, code.AssignedUserId)
	assert.Equal(t, 1, code.MaxUses)
}

// 诱捕标记可在后台创建/编辑（muw.5 起不再需要手工 SQL）。
func TestRedemptionTrapFlagManagedFromAdmin(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}, &model.RedemptionUse{}))

	// 建一条带诱捕标记的邀请码
	recorder := performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"invite-trap","quota":0,"count":1,"type":2,"max_uses":3,"is_trap":true}`)
	assert.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())
	var code model.Redemption
	require.NoError(t, db.Where("name = ?", "invite-trap").First(&code).Error)
	assert.True(t, code.IsTrap)
	assert.Equal(t, common.RedemptionCodeTypeInvite, code.Type)

	// 编辑里收竿（关掉诱捕标记），其余字段保留
	recorder = performRedemptionRequest(t, http.MethodPut, fmt.Sprintf("/api/redemption/%d", code.Id),
		fmt.Sprintf(`{"id":%d,"name":"invite-trap-off","quota":0,"expired_time":0,"is_trap":false}`, code.Id))
	assert.Contains(t, recorder.Body.String(), `"success":true`, recorder.Body.String())
	var reloaded model.Redemption
	require.NoError(t, db.First(&reloaded, code.Id).Error)
	assert.False(t, reloaded.IsTrap)
	assert.Equal(t, "invite-trap-off", reloaded.Name)

	// 充值码不接受诱捕标记（避免把兑换码变成钓具）
	recorder = performRedemptionRequest(t, http.MethodPost, "/api/redemption/",
		`{"name":"topup-not-trap","quota":100,"count":1,"type":1,"is_trap":true}`)
	assert.Contains(t, recorder.Body.String(), `"success":true`)
	var topup model.Redemption
	require.NoError(t, db.Where("name = ?", "topup-not-trap").First(&topup).Error)
	assert.False(t, topup.IsTrap)
}

func performRedemptionRequest(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	c.Set("username", "root-operator")
	c.Set(common.RequestIdKey, "redemption-test-request")
	if method == http.MethodPost {
		AddRedemption(c)
	} else {
		UpdateRedemption(c)
	}
	return recorder
}
