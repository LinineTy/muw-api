// @muw-owned
// 模型自动禁用：管理端读写规则表，并给出「现在哪几条正在生效」。
package controller

import (
	"net/http"
	"sort"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_guard"
	"github.com/gin-gonic/gin"
)

// modelGuardStatus 一条规则的当前状态（界面据此显示「生效中 / 已放行」）。
type modelGuardStatus struct {
	Id          string `json:"id"`
	Active      bool   `json:"active"`
	Until       string `json:"until,omitempty"`
	UsedPercent string `json:"used_percent,omitempty"`
}

// modelGuardView 是规则表接口的响应体。
type modelGuardView struct {
	Rules  []model_guard.Rule `json:"rules"`
	Status []modelGuardStatus `json:"status"`
	Models []string           `json:"models"`
}

// GetModelGuard 返回规则表、每条规则的当前状态，以及可选模型清单（界面下拉用）。
// modelGuardModelNames 给规则编辑器列可选模型：渠道声明过的全部模型（含当前停用的
// 渠道），再并上规则里已经写着的名字 —— 否则渠道一被自动禁用，模型就从下拉里消失，
// 想给它写规则都选不上。
func modelGuardModelNames(rules []model_guard.Rule) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(rules))
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, name := range model.GetDeclaredModels() {
		add(name)
	}
	if len(out) == 0 {
		for _, name := range model.GetEnabledModels() {
			add(name)
		}
	}
	for _, rule := range rules {
		for _, name := range rule.Models {
			add(name)
		}
	}
	sort.Strings(out)
	return out
}

func GetModelGuard(c *gin.Context) {
	rules := model_guard.Rules()
	if rules == nil {
		rules = []model_guard.Rule{}
	}
	status := make([]modelGuardStatus, 0, len(rules))
	for _, rule := range rules {
		item := modelGuardStatus{Id: rule.Id}
		if rule.IsChannelRule() {
			// 渠道规则不动模型：生效与否只看窗口/余量，渠道本身的停用状态在渠道页看
			item.Active = service.ChannelRuleActive(rule)
			status = append(status, item)
			continue
		}
		for _, modelName := range rule.Models {
			hit, blocked := service.CheckModelGuard(modelName)
			if !blocked || hit.RuleId != rule.Id {
				continue
			}
			item.Active = true
			item.Until = hit.UntilLabel
			if hit.QuotaRule {
				item.UsedPercent = strconv.FormatFloat(hit.UsedPercent, 'f', 1, 64)
			}
			break
		}
		status = append(status, item)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": modelGuardView{
			Rules:  rules,
			Status: status,
			Models: modelGuardModelNames(rules),
		},
	})
}

type modelGuardUpdateRequest struct {
	Rules []model_guard.Rule `json:"rules"`
}

// UpdateModelGuard 整表保存规则。校验不过直接拒绝，不做「尽力而为」的部分写入。
func UpdateModelGuard(c *gin.Context) {
	var request modelGuardUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	rules := model_guard.Normalize(request.Rules)
	if err := model_guard.Validate(rules); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	encoded, err := common.Marshal(rules)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Set("audit_option_key", model_guard.OptionKey)
	if err := model.UpdateOption(model_guard.OptionKey, string(encoded)); err != nil {
		common.ApiError(c, err)
		return
	}
	// 保存后立刻按最新余量重算一次：否则余量规则要等下一个 30 秒轮询才生效
	service.RefreshModelGuardQuotaState(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
