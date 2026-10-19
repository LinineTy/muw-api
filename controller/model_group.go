// @muw-owned
package controller

import (
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// 模型组与渠道×模型分配的管理端接口（步骤④：让 ② 的能力有地方点）。

func AdminListModelGroups(c *gin.Context) {
	groups, err := model.ListModelGroupsWithStats()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, groups)
}

type AdminSaveModelGroupRequest struct {
	Id          int    `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Remark      string `json:"remark"`
	Enabled     bool   `json:"enabled"`
}

func AdminSaveModelGroup(c *gin.Context) {
	var req AdminSaveModelGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	saved, err := model.SaveModelGroup(model.ModelGroup{
		Id:          req.Id,
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Remark:      req.Remark,
		Enabled:     req.Enabled,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	common.ApiSuccess(c, saved)
}

func AdminDeleteModelGroup(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.DeleteModelGroup(id); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	common.ApiSuccess(c, nil)
}

func AdminGetModelGroupModels(c *gin.Context) {
	groupId, err := strconv.Atoi(c.Query("group_id"))
	if err != nil || groupId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	mounts, err := model.ListModelGroupMounts(groupId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, mounts)
}

// AdminToggleModelGroupModel 单条"这个组还给不给用这个模型"：关掉不动渠道勾选。
func AdminToggleModelGroupModel(c *gin.Context) {
	var req struct {
		GroupId   int    `json:"group_id"`
		ModelName string `json:"model_name"`
		Enabled   bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.GroupId <= 0 || req.ModelName == "" {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.SetModelGroupModelEnabled(req.GroupId, req.ModelName, req.Enabled); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	common.ApiSuccess(c, nil)
}

type AdminSaveModelGroupModelsRequest struct {
	GroupId int      `json:"group_id"`
	Models  []string `json:"models"`
}

func AdminSaveModelGroupModels(c *gin.Context) {
	var req AdminSaveModelGroupModelsRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.GroupId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.SetModelGroupModelNames(req.GroupId, req.Models); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	common.ApiSuccess(c, nil)
}

func AdminGetUserGroupModelGroups(c *gin.Context) {
	userGroup := c.Query("user_group")
	if userGroup == "" {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	ids, err := model.GetUserGroupModelGroupIds(userGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, ids)
}

type AdminSaveUserGroupModelGroupsRequest struct {
	UserGroup     string `json:"user_group"`
	ModelGroupIds []int  `json:"model_group_ids"`
}

func AdminSaveUserGroupModelGroups(c *gin.Context) {
	var req AdminSaveUserGroupModelGroupsRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.UserGroup == "" {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.SetUserGroupModelGroupIds(req.UserGroup, req.ModelGroupIds); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func AdminListAssignments(c *gin.Context) {
	channelId, _ := strconv.Atoi(c.Query("channel_id"))
	groupId, _ := strconv.Atoi(c.Query("model_group_id"))
	rows, err := model.ListAssignments(channelId, groupId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

type AdminToggleAssignmentRequest struct {
	ChannelId int    `json:"channel_id"`
	Group     string `json:"group"`
	Model     string `json:"model"`
	Enabled   bool   `json:"enabled"`
}

// AdminToggleAssignment 单条开关：关掉 = 这条渠道不再为这个模型组服务这个模型。
func AdminToggleAssignment(c *gin.Context) {
	var req AdminToggleAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChannelId <= 0 || req.Group == "" || req.Model == "" {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.SetAssignmentEnabled(req.ChannelId, req.Group, req.Model, req.Enabled); err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	common.ApiSuccess(c, nil)
}

// ── 四层限速的管理面 ────────────────────────────────────────

func AdminListRateLimits(c *gin.Context) {
	rows, err := model.ListRateLimits(c.Query("scope"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

// AdminSaveRateLimit 新增/修改一条限速（scope 决定哪些字段有意义）。
func AdminSaveRateLimit(c *gin.Context) {
	var req model.RateLimit
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	saved, err := model.SaveRateLimit(req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, saved)
}

func AdminDeleteRateLimit(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.DeleteRateLimit(id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// AdminModelGroupChannels 某个模型组的"模型 × 渠道"矩阵（挑渠道界面一次拿全）。
func AdminModelGroupChannels(c *gin.Context) {
	id, err := strconv.Atoi(c.Query("model_group_id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	rows, err := model.ModelGroupChannelMatrix(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

// AdminSaveModelGroupModelChannels 保存某模型组对某模型挑中的渠道（整集合覆盖）。
func AdminSaveModelGroupModelChannels(c *gin.Context) {
	var req struct {
		ModelGroupId int    `json:"model_group_id"`
		ModelName    string `json:"model_name"`
		ChannelIds   []int  `json:"channel_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.SetModelGroupModelChannels(req.ModelGroupId, req.ModelName, req.ChannelIds); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// AdminListUserGroups 返回用户组清单：真实用户在用的组 ∪ 配过用户组倍率的组 ∪ 已有可用分配的组。
// （"用户组"是身份维度；模型组是另一个名字空间，候选里不能混。）
func AdminListUserGroups(c *gin.Context) {
	names, err := model.ListUserGroups()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	for userGroup := range ratio_setting.GetGroupRatioSetting().GroupGroupRatio.ReadAll() {
		if n := strings.TrimSpace(userGroup); n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": names})
}
