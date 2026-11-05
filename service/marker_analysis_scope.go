// @muw-owned
package service

import (
	"net/http"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// 标记词分析的输入口径：只喂「结论未定」的消息。
//
// 分析模型的唯一价值是从我们还不认识的上游拒绝文案里挖新的标记词。因此两类日志不该进池：
//  1. 系统限制类：本站限速、模型自动禁用、上下文超限、余额/订阅不足、无可用渠道，以及
//     上游的鉴权/限流/超时/5xx —— 这些不含内容信息，喂进去只会让模型在「宁可多报」的
//     取向产出一批无关候选，审核员还得逐条否；
//  2. 本地敏感词拦截（sensitive_words_detected）—— 命中即已判定违规，对应的标记词本来
//     就在库里，再让模型"发现"一遍是重复劳动。
//
// 写入时打标、取数时过滤，两边共用这一个键，避免以后再靠错误文本猜。
const MarkerAnalysisExemptKey = "marker_analysis_exempt"

// markerAnalysisExemptPattern 供 SQL 过滤。LogOther 序列化成紧凑 JSON，键值之间没有空格。
const markerAnalysisExemptPattern = `%"marker_analysis_exempt":true%`

// MarkerAnalysisExemptAPIError 判断一条失败是否属于「不需要标记词分析」的类别。
// 判定按状态码与错误码，不看错误文本：上游内容审核拒绝既可能是 400 也可能是 429，
// 按文本猜会误伤。
func MarkerAnalysisExemptAPIError(err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	switch err.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	}
	if err.StatusCode >= http.StatusInternalServerError {
		return true
	}
	switch err.GetErrorCode() {
	case types.ErrorCodeSensitiveWordsDetected,
		types.ErrorCodeRateLimitExceeded,
		types.ErrorCodeContextWindowExceeded,
		types.ErrorCodeModelUnavailable,
		types.ErrorCodeModelNotFound,
		types.ErrorCodeCountTokenFailed,
		types.ErrorCodeModelPriceError,
		types.ErrorCodeDoRequestFailed,
		types.ErrorCodeGetChannelFailed,
		types.ErrorCodeGenRelayInfoFailed,
		types.ErrorCodeReadRequestBodyFailed,
		types.ErrorCodeReadResponseBodyFailed,
		types.ErrorCodeEmptyResponse,
		types.ErrorCodeChannelInvalidKey,
		types.ErrorCodeChannelNoAvailableKey,
		types.ErrorCodeChannelResponseTimeExceeded:
		return true
	}
	return false
}

// MarkErrorLogAnalysisScope 按错误归类给错误日志的 other 打上排除标记（幂等）。
func MarkErrorLogAnalysisScope(other *model.LogOther, err *types.NewAPIError) {
	if other == nil || !MarkerAnalysisExemptAPIError(err) {
		return
	}
	other.SetPublic(MarkerAnalysisExemptKey, true)
}
