// @muw-owned
package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/common"
)

// 私钥只写不读：设置接口不能把它回传给页面，只给一个「配没配」的布尔。
func TestGetOptionsHidesAlipayPrivateKey(t *testing.T) {
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{
		"alipay_setting.app_id":      "2021000000000000",
		"alipay_setting.private_key": "-----BEGIN PRIVATE KEY-----",
	}
	t.Cleanup(func() { common.OptionMap = previousMap })

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)

	GetOptions(context)

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload struct {
		Success bool `json:"success"`
		Data    []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Success)

	values := map[string]string{}
	for _, option := range payload.Data {
		require.NotEqual(t, "alipay_setting.private_key", option.Key)
		values[option.Key] = option.Value
	}
	require.Equal(t, "2021000000000000", values["alipay_setting.app_id"])
	require.Equal(t, "true", values["AlipayKeyConfigured"])
}

func TestGetOptionsReportsMissingAlipayPrivateKey(t *testing.T) {
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{"alipay_setting.app_id": "2021000000000000"}
	t.Cleanup(func() { common.OptionMap = previousMap })

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)

	GetOptions(context)

	var payload struct {
		Data []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	values := map[string]string{}
	for _, option := range payload.Data {
		values[option.Key] = option.Value
	}
	require.Equal(t, "false", values["AlipayKeyConfigured"])
}
