// @muw-owned
package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// 系统限制类与本地敏感词拦截不进分析池；内容侧（含上游审核拒绝）必须留。
func TestMarkerAnalysisExemptAPIError(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		code     types.ErrorCode
		wantSkip bool
	}{
		{"用户组限速 429", http.StatusTooManyRequests, types.ErrorCodeRateLimitExceeded, true},
		{"上游 429", http.StatusTooManyRequests, types.ErrorCodeBadResponseStatusCode, true},
		{"上游 500", http.StatusInternalServerError, types.ErrorCodeBadResponseStatusCode, true},
		{"鉴权 401", http.StatusUnauthorized, types.ErrorCodeBadResponseStatusCode, true},
		{"余额不足 403", http.StatusForbidden, types.ErrorCodeInsufficientUserQuota, true},
		{"本地敏感词拦截", http.StatusBadRequest, types.ErrorCodeSensitiveWordsDetected, true},
		{"上下文超限", http.StatusBadRequest, types.ErrorCodeContextWindowExceeded, true},
		{"模型自动禁用 503", http.StatusServiceUnavailable, types.ErrorCodeModelUnavailable, true},
		{"上游内容审核拒绝 400", http.StatusBadRequest, types.ErrorCodeBadResponseStatusCode, false},
		{"上游提示词被拒", http.StatusBadRequest, types.ErrorCodePromptBlocked, false},
		{"上游参数错误 400", http.StatusBadRequest, types.ErrorCodeInvalidRequest, false},
	}
	for _, tc := range cases {
		err := types.NewErrorWithStatusCode(errors.New(tc.name), tc.code, tc.status)
		if got := MarkerAnalysisExemptAPIError(err); got != tc.wantSkip {
			t.Fatalf("%s: exempt=%v, want %v", tc.name, got, tc.wantSkip)
		}
	}
	if MarkerAnalysisExemptAPIError(nil) {
		t.Fatalf("nil error must stay in the analysis pool")
	}
}

// 打标记要落到 other 的 JSON 上：取数侧是按这个字面量过滤的，键名不一致等于没过滤。
func TestMarkErrorLogAnalysisScopeWritesFilterableKey(t *testing.T) {
	other := model.NewLogOther()
	MarkErrorLogAnalysisScope(other, types.NewErrorWithStatusCode(errors.New("429"), types.ErrorCodeRateLimitExceeded, http.StatusTooManyRequests))
	raw := other.JSONString()
	if !containsSubstring(raw, `"`+MarkerAnalysisExemptKey+`":true`) {
		t.Fatalf("exempt marker missing from log other: %s", raw)
	}

	kept := model.NewLogOther()
	MarkErrorLogAnalysisScope(kept, types.NewErrorWithStatusCode(errors.New("content filter"), types.ErrorCodeBadResponseStatusCode, http.StatusBadRequest))
	if containsSubstring(kept.JSONString(), MarkerAnalysisExemptKey) {
		t.Fatalf("content rejection must stay in the analysis pool: %s", kept.JSONString())
	}
}

// 已被现有标记词命中的文案不再喂模型；空文本与重复文本也要挡住。
func TestSelectMarkerAnalysisCandidates(t *testing.T) {
	settings := &operation_setting.CreditScoreSetting{
		ViolationMarkers: "Content violates usage guidelines\nis sensitive",
	}
	logs := []model.Log{
		{Id: 1, Content: "Content violates usage guidelines: violence"},
		{Id: 2, Content: "inference exceeds tpm/rpm limit"},
		{Id: 3, Content: "inference exceeds tpm/rpm limit"},
		{Id: 4, Content: "   "},
		{Id: 5, Content: "Failed check: SAFETY_CHECK_TYPE"},
	}
	out := selectMarkerAnalysisCandidates(logs, settings)
	ids := make([]int, 0, len(out))
	for _, c := range out {
		ids = append(ids, c.Id)
	}
	want := []int{2, 5}
	if len(ids) != len(want) {
		t.Fatalf("candidates = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("candidates = %v, want %v", ids, want)
		}
	}
}

func containsSubstring(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
