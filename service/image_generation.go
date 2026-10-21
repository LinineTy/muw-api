package service

import (
	"errors"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
)

// endpointTypesFor 读模型声明的端点能力；抽成变量便于测试注入（生产固定走定价缓存）。
var endpointTypesFor = model.GetModelSupportEndpointTypes

// imageRelayMode 判定这次中转是不是图片端点。生成与编辑共用同一套模型能力，两者都算。
func imageRelayMode(mode int) bool {
	switch mode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		return true
	default:
		return false
	}
}

// SupportsImageGeneration 报告模型是否声明了 image-generation 端点。
// 能力表来自定价缓存（GetModelSupportEndpointTypes）：渠道类型推断的端点与 models 表
// endpoints 配置的并集，所以给模型配上端点即可，不需要改代码。
func SupportsImageGeneration(modelName string) bool {
	if modelName == "" {
		return false
	}
	return slices.Contains(endpointTypesFor(modelName), constant.EndpointTypeImageGeneration)
}

// FilterModelsByEndpoint 只保留声明了 endpoint 能力的模型名，保持原有顺序。
// 与 SupportsImageGeneration 同源，供 /api/user/models?capability= 使用。
func FilterModelsByEndpoint(names []string, endpoint constant.EndpointType) []string {
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if slices.Contains(endpointTypesFor(name), endpoint) {
			filtered = append(filtered, name)
		}
	}
	return filtered
}

// CheckImageGenerationModel 拦截「用对话模型打图片接口」。图片端点只接受声明了
// image-generation 能力的模型：对话模型打进来只会被上游 404（既污染使用日志，也可能
// 让便宜的对话模型顶替绘图模型计费）。判定在选渠道之前，带 SkipRetry —— 模型能力与
// 渠道无关，换渠道也不会变成图片模型。
func CheckImageGenerationModel(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if info == nil || !imageRelayMode(info.RelayMode) {
		return nil
	}
	// 模型名为空时不在这里判定：分发器会把它补成默认图片模型，缺名应当由下游报错。
	if info.OriginModelName == "" {
		return nil
	}
	if SupportsImageGeneration(info.OriginModelName) {
		return nil
	}
	return types.NewError(
		errors.New(i18n.T(c, i18n.MsgRelayModelNotImageModel, map[string]any{"Model": info.OriginModelName})),
		types.ErrorCodeInvalidRequest,
		types.ErrOptionWithStatusCode(http.StatusBadRequest),
		types.ErrOptionWithSkipRetry(),
	)
}
