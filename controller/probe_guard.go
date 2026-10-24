// @muw-owned
package controller

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// GetProbeFlags 测活命中列表（RootAuth）。status 为空不限；user_id>0 只看该用户。
func GetProbeFlags(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	userId, _ := strconv.Atoi(c.Query("user_id"))
	status := strings.TrimSpace(c.Query("status"))
	flags, total, err := model.ListProbeFlags(status, userId, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(flags)
	common.ApiSuccess(c, pageInfo)
}

// GetProbeGuardStats 概览：各状态命中数（列表页角标/筛选计数用）。
func GetProbeGuardStats(c *gin.Context) {
	counts, err := model.CountProbeFlagsByStatus()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var total int64
	for _, n := range counts {
		total += n
	}
	common.ApiSuccess(c, gin.H{"total": total, "status": counts})
}

type probeFlagUpdateRequest struct {
	Status string `json:"status"` // confirmed（确认）/ dismissed（误判）/ tagged（退回待处置）
	Action string `json:"action"` // 可空；disable = 顺带停用该账号
	Remark string `json:"remark"`
}

// UpdateProbeFlag 复核一条命中：确认 / 驳回（误判）/ 退回待处置；Action=disable 时顺带停用。
// 停用原因优先用调用方给的 remark，没给就按命中数据自动生成（本人登录被拒时能看到）。
func UpdateProbeFlag(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req probeFlagUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		common.ApiErrorMsg(c, "缺少 status")
		return
	}
	flag, err := model.GetProbeFlag(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	remark := strings.TrimSpace(req.Remark)
	if err := model.UpdateProbeFlagStatus(id, status, truncateRunes(remark, 255)); err != nil {
		common.ApiError(c, err)
		return
	}
	result := gin.H{"id": id, "status": status}
	if req.Action == "disable" {
		reason := remark
		if reason == "" {
			reason = probeFlagReason(flag)
		}
		if err := model.DisableUserByProbeGuard(flag.UserId, truncateRunes(reason, 255)); err != nil {
			common.ApiError(c, err)
			return
		}
		result["disabled_user_id"] = flag.UserId
	}
	common.ApiSuccess(c, result)
}

// probeFlagReason 按命中数据生成"给人看"的停用原因（会渲染在被封账号登录被拒的页面上）。
func probeFlagReason(flag *model.ProbeFlag) string {
	minutes := (flag.WindowEnd - flag.WindowStart) / 60
	if minutes <= 0 {
		minutes = 1
	}
	when := time.Unix(flag.WindowEnd, 0).Format("2006-01-02")
	if flag.Kind == model.ProbeFlagKindCadence {
		// 节律类：本人一眼该看到的是"连了多久、发了多少次、用了几条话术"。
		hours := float64(minutes) / 60
		return fmt.Sprintf("测活封禁 %s：连续 %.1f 小时以固定节律自动请求 %d 次（%d 个模型、仅 %d 条不同提示词、基本非流式），属自动化探活/压测，无任何正常使用。违反《服务协议》使用规范「禁止测活/压测/刷量」。",
			when, hours, flag.RequestCount, flag.DistinctModels, cadencePromptCount(flag))
	}
	return fmt.Sprintf("测活封禁 %s：%d 分钟内用同一句话术（%s）跨 %d 个模型发出 %d 次探测请求，无任何正常使用。违反《服务协议》使用规范「禁止测活/压测/刷量」。",
		when, minutes, flag.PromptSample, flag.DistinctModels, flag.RequestCount)
}

// cadencePromptCount 从证据 JSON 里取话术条数；解析失败就给 0（文案退回不写条数）。
func cadencePromptCount(flag *model.ProbeFlag) int {
	var ev struct {
		DistinctPrompts int `json:"distinct_prompts"`
	}
	if flag.Evidence == "" || json.Unmarshal([]byte(flag.Evidence), &ev) != nil {
		return 0
	}
	return ev.DistinctPrompts
}

// truncateRunes 按 rune 边界截断（remark 是 varchar(255)，中文按 1 字符算）。
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}
