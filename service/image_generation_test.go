package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubEndpointTypes 让能力表可控：只有图片模型声明了 image-generation。
func stubEndpointTypes(t *testing.T) {
	t.Helper()
	original := endpointTypesFor
	t.Cleanup(func() { endpointTypesFor = original })

	imageModels := map[string]bool{
		"SenseNova-U1.5-Lite": true,
		"dall-e-3":            true,
		"gpt-image-1":         true,
	}
	endpointTypesFor = func(modelName string) []constant.EndpointType {
		if imageModels[modelName] {
			return []constant.EndpointType{constant.EndpointTypeImageGeneration, constant.EndpointTypeOpenAI}
		}
		return []constant.EndpointType{constant.EndpointTypeOpenAI}
	}
}

func newImageRequestContext() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	return c
}

func TestCheckImageGenerationModel(t *testing.T) {
	require.NoError(t, i18n.Init())
	stubEndpointTypes(t)
	c := newImageRequestContext()

	for _, mode := range []int{relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits} {
		t.Run("chat model is rejected", func(t *testing.T) {
			apiErr := CheckImageGenerationModel(c, &relaycommon.RelayInfo{
				RelayMode:       mode,
				OriginModelName: "DeepSeek-V4.1-Flash",
			})
			require.NotNil(t, apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.True(t, types.IsSkipRetryError(apiErr), "模型能力与渠道无关，不该重试")
			assert.Contains(t, apiErr.Error(), "DeepSeek-V4.1-Flash")
		})
	}

	t.Run("image model passes", func(t *testing.T) {
		assert.Nil(t, CheckImageGenerationModel(c, &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeImagesGenerations,
			OriginModelName: "SenseNova-U1.5-Lite",
		}))
	})

	t.Run("chat mode is untouched", func(t *testing.T) {
		assert.Nil(t, CheckImageGenerationModel(c, &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			OriginModelName: "DeepSeek-V4.1-Flash",
		}))
	})

	t.Run("empty model name is not judged here", func(t *testing.T) {
		assert.Nil(t, CheckImageGenerationModel(c, &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeImagesGenerations,
		}))
	})
}

func TestFilterModelsByEndpoint(t *testing.T) {
	stubEndpointTypes(t)

	names := []string{"DeepSeek-V4.1-Flash", "SenseNova-U1.5-Lite", "gpt-image-1", ""}
	assert.Equal(t,
		[]string{"SenseNova-U1.5-Lite", "gpt-image-1"},
		FilterModelsByEndpoint(names, constant.EndpointTypeImageGeneration),
	)
	assert.Empty(t, FilterModelsByEndpoint(names, constant.EndpointType("unknown-endpoint")))
	assert.Empty(t, FilterModelsByEndpoint(nil, constant.EndpointTypeImageGeneration))
}
