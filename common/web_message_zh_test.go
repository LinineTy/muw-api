package common

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalizedTextUsesChineseTranslation(t *testing.T) {
	message := NewMessage("Invalid parameters")
	assert.Equal(t, "参数无效", message.LocalizedText("zh"))
	assert.Equal(t, "Invalid parameters", message.LocalizedText("en"))
}

func TestLocalizedTextRendersParams(t *testing.T) {
	message := NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": 4294})
	assert.Equal(t, "充值数量不能大于 4294", message.LocalizedText("zh"))
	// 英文源文本渲染路径不变
	assert.Equal(t, "Top-up amount cannot exceed 4294", message.Error())
}

func TestLocalizedTextFallsBackToSourceText(t *testing.T) {
	message := NewMessage("A message with no translation yet")
	assert.Equal(t, "A message with no translation yet", message.LocalizedText("zh"))
}

func TestWebMessageLanguage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ accept, want string }{
		{"", "en"},
		{"zh-CN,zh;q=0.9,en;q=0.8", "zh"},
		{"en-US,en;q=0.9", "en"},
		{"ja-JP", "en"},
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("GET", "/", nil)
		if tc.accept != "" {
			c.Request.Header.Set("Accept-Language", tc.accept)
		}
		assert.Equal(t, tc.want, WebMessageLanguage(c), tc.accept)
	}
}

func TestApiErrorResponseKeepsEnglishKeyAndLocalizesMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("POST", "/", nil)
	c.Request.Header.Set("Accept-Language", "zh-CN")

	ApiErrorT(c, "Top-up amount cannot exceed {{max}}", map[string]any{"max": 4294})

	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	assert.Equal(t, "充值数量不能大于 4294", body["message"])
	assert.Equal(t, "Top-up amount cannot exceed {{max}}", body["message_key"])
	assert.Equal(t, float64(4294), body["message_params"].(map[string]any)["max"])
}

func TestApiSuccessResponseLocalizesMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("POST", "/", nil)
	c.Request.Header.Set("Accept-Language", "zh-CN")

	ApiSuccessT(c, "Backup codes regenerated successfully", nil)

	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	assert.Equal(t, "备份代码重新生成成功", body["message"])
	assert.Equal(t, "Backup codes regenerated successfully", body["message_key"])
}
