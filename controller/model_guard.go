// @muw-owned
// 模型自动禁用：管理端读写规则表，并给出「现在哪几条正在生效」。
package controller

import (
	"net/http"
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
func GetModelGuard(c *gin.Context) {
	rules := model_guard.Rules()
	if rules == nil {
		rules = []model_guard.Rule{}
	}
	status := make([]modelGuardStatus, 0, len(rules))
	for _, rule := range rules {
		item := modelGuardStatus{Id: rule.Id}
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
			Models: model.GetEnabledModels(),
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
