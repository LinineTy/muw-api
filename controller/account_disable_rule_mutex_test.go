// @muw-owned
package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
)

// 两套自动停用必须互斥：同时开时 validateAccount 要拦下。
func TestValidateAccountDisableModesAreMutuallyExclusive(t *testing.T) {
	provider := "zhipu"
	plan := &provider
	none := string(service.CodingPlanProviderDisabled)
	empty := ""

	cases := []struct {
		name    string
		account *model.Account
		wantErr bool
	}{
		{
			name:    "只开套餐",
			account: &model.Account{Name: "a", CodingPlanProvider: plan},
		},
		{
			name:    "只开手动规则",
			account: &model.Account{Name: "a", DisableStatusCodes: "429", DisableKeywords: "insufficient"},
		},
		{
			name:    "两个都开 -> 拦下",
			account: &model.Account{Name: "a", CodingPlanProvider: plan, DisableStatusCodes: "429", DisableKeywords: "insufficient"},
			wantErr: true,
		},
		{
			name:    "套餐显式关闭 + 规则 -> 放行",
			account: &model.Account{Name: "a", CodingPlanProvider: &none, DisableStatusCodes: "429", DisableKeywords: "insufficient"},
		},
		{
			name:    "规则只填状态码也算开 -> 拦下",
			account: &model.Account{Name: "a", CodingPlanProvider: plan, DisableStatusCodes: "429"},
			wantErr: true,
		},
		{
			name:    "规则只填关键词、没有状态码 -> 不算开",
			account: &model.Account{Name: "a", CodingPlanProvider: plan, DisableKeywords: "insufficient"},
		},
		{
			name:    "套餐为空串 + 规则 -> 放行",
			account: &model.Account{Name: "a", CodingPlanProvider: &empty, DisableStatusCodes: "429", DisableKeywords: "x"},
		},
	}
	for _, tc := range cases {
		err := validateAccount(tc.account, false)
		if tc.wantErr && err == nil {
			t.Fatalf("%s: 期望被拦下，实际通过", tc.name)
		}
		if !tc.wantErr && err != nil {
			t.Fatalf("%s: 期望通过，实际被拦: %v", tc.name, err)
		}
	}
}
