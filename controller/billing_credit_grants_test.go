package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCreditGrants(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	require.NoError(t, db.AutoMigrate(&model.Token{}))

	previousDisplay, previousUnit := common.DisplayTokenStatEnabled, common.QuotaPerUnit
	previousRate := operation_setting.USDExchangeRate
	previousType := operation_setting.GetGeneralSetting().QuotaDisplayType
	t.Cleanup(func() {
		common.DisplayTokenStatEnabled, common.QuotaPerUnit = previousDisplay, previousUnit
		operation_setting.USDExchangeRate = previousRate
		operation_setting.GetGeneralSetting().QuotaDisplayType = previousType
	})
	common.QuotaPerUnit = 500000
	operation_setting.USDExchangeRate = 7.3

	user := model.User{
		Username:  "credit-grants-user",
		Quota:     5000000,
		UsedQuota: 2500000,
		Group:     "default",
		AffCode:   "credit-grants-aff",
	}
	require.NoError(t, db.Create(&user).Error)

	token := model.Token{
		UserId:      user.Id,
		Key:         "credit-grants-token",
		Name:        "credit-grants",
		RemainQuota: 1000000,
		UsedQuota:   500000,
	}
	require.NoError(t, db.Create(&token).Error)

	unlimitedToken := model.Token{
		UserId:         user.Id,
		Key:            "credit-grants-unlimited",
		Name:           "credit-grants-unlimited",
		UnlimitedQuota: true,
		UsedQuota:      300000,
	}
	require.NoError(t, db.Create(&unlimitedToken).Error)

	call := func(tokenId int) OpenAICreditGrantsResponse {
		t.Helper()
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		context.Request = httptest.NewRequest(http.MethodGet, "/v1/dashboard/billing/credit_grants", nil)
		context.Set("id", user.Id)
		context.Set("token_id", tokenId)
		GetCreditGrants(context)
		require.Equal(t, http.StatusOK, recorder.Code)
		var body OpenAICreditGrantsResponse
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		return body
	}

	t.Run("user scope in USD", func(t *testing.T) {
		common.DisplayTokenStatEnabled = false
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
		body := call(0)
		assert.Equal(t, "credit_summary", body.Object)
		assert.InDelta(t, 15, body.TotalGranted, 1e-9)
		assert.InDelta(t, 5, body.TotalUsed, 1e-9)
		assert.InDelta(t, 10, body.TotalAvailable, 1e-9)
	})

	t.Run("user scope in CNY", func(t *testing.T) {
		common.DisplayTokenStatEnabled = false
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
		body := call(0)
		assert.InDelta(t, 15*7.3, body.TotalGranted, 1e-9)
		assert.InDelta(t, 5*7.3, body.TotalUsed, 1e-9)
		assert.InDelta(t, 10*7.3, body.TotalAvailable, 1e-9)
	})

	t.Run("user scope in TOKENS", func(t *testing.T) {
		common.DisplayTokenStatEnabled = false
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
		body := call(0)
		assert.InDelta(t, 7500000, body.TotalGranted, 1e-9)
		assert.InDelta(t, 2500000, body.TotalUsed, 1e-9)
		assert.InDelta(t, 5000000, body.TotalAvailable, 1e-9)
	})

	t.Run("token scope", func(t *testing.T) {
		common.DisplayTokenStatEnabled = true
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
		body := call(token.Id)
		assert.InDelta(t, 3, body.TotalGranted, 1e-9)
		assert.InDelta(t, 1, body.TotalUsed, 1e-9)
		assert.InDelta(t, 2, body.TotalAvailable, 1e-9)
	})

	t.Run("unlimited token mirrors subscription sentinel", func(t *testing.T) {
		common.DisplayTokenStatEnabled = true
		operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
		body := call(unlimitedToken.Id)
		assert.InDelta(t, 100000000, body.TotalGranted, 1e-9)
		assert.InDelta(t, 100000000, body.TotalAvailable, 1e-9)
		assert.InDelta(t, 0.6, body.TotalUsed, 1e-9)
	})
}
