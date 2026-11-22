// @muw-owned
package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// 每日通知巡检（）：一次跑两件事。
//
//  1. 可用模型变化：按「用户组 → 被分配的模型组 → 模型组挂载的模型」算集合，
//     与上一次快照对比，只报"变少了"。新增不推 —— 对用户来说那是噪音。
//  2. 模型健康摘要：过去 24 小时成功率跌破阈值的模型，汇总一条发给管理员。
//
// 两件事共用同一次调度，因为它们的节奏一样（一天一次），且都需要"没有变化就不打扰"。

const (
	modelSnapshotOptionKey = "notify.model_snapshot"

	healthDigestWindow     = 24 * 3600
	healthDigestMinSamples = 20
	healthDigestAlertRate  = 0.95
	healthDigestMaxRows    = 8
	modelChangeNotifyLimit = 5000
)

// ModelChangeRunSummary 是一次模型变化巡检的结果（落系统任务 summary，便于事后核对）。
type ModelChangeRunSummary struct {
	Groups      int      `json:"groups"`
	Changed     []string `json:"changed_groups"`
	Notified    int      `json:"notified_users"`
	BaselineNew bool     `json:"baseline_created"`
}

// HealthDigestRunSummary 是健康摘要的结果。
type HealthDigestRunSummary struct {
	Checked  int      `json:"models_checked"`
	Flagged  int      `json:"models_flagged"`
	Notified int      `json:"admins_notified"`
	Samples  []string `json:"flagged_models"`
}

// RunModelChangeWatch 比对可用模型集合，把"变少"推给受影响用户组的用户。
// 第一次运行只建立基线，不发通知。
func RunModelChangeWatch() (ModelChangeRunSummary, error) {
	summary := ModelChangeRunSummary{}
	current, err := currentUsableModelsByUserGroup()
	if err != nil {
		return summary, err
	}
	summary.Groups = len(current)

	previous, hasPrevious := loadModelSnapshot()
	summary.BaselineNew = !hasPrevious

	if hasPrevious {
		groups := make([]string, 0, len(current))
		for group := range current {
			groups = append(groups, group)
		}
		sort.Strings(groups)
		for _, group := range groups {
			old, ok := previous[group]
			if !ok {
				continue
			}
			removed := modelSetDifference(old, current[group])
			if len(removed) == 0 {
				continue
			}
			notified, notifyErr := notifyModelRemoval(group, removed)
			summary.Notified += notified
			if notifyErr != nil {
				common.SysError(common.LogText("notify model change for group %s failed: %s", group, notifyErr.Error()))
			}
			summary.Changed = append(summary.Changed, group)
			common.SysLog(common.LogText("model change detected: group=%s removed=%d notified=%d", group, len(removed), notified))
		}
	}

	if err := saveModelSnapshot(current); err != nil {
		return summary, err
	}
	return summary, nil
}

// RunHealthDigest 汇总过去 24 小时成功率偏低的模型；没有异常就不发。
func RunHealthDigest(now int64) (HealthDigestRunSummary, error) {
	summary := HealthDigestRunSummary{}
	cutoff := now - healthDigestWindow

	var rows []struct {
		ModelName string
		Total     int64
		Success   int64
	}
	if err := model.DB.Model(&model.ChannelTestRecord{}).
		Select("model_name, COUNT(*) AS total, SUM(CASE WHEN success THEN 1 ELSE 0 END) AS success").
		Where("created_at >= ?", cutoff).
		Group("model_name").
		Scan(&rows).Error; err != nil {
		return summary, err
	}
	summary.Checked = len(rows)

	type flagged struct {
		name  string
		total int64
		ok    int64
		rate  float64
	}
	bad := make([]flagged, 0, len(rows))
	for _, row := range rows {
		if row.Total < healthDigestMinSamples {
			continue
		}
		rate := float64(row.Success) / float64(row.Total)
		if rate >= healthDigestAlertRate {
			continue
		}
		bad = append(bad, flagged{name: row.ModelName, total: row.Total, ok: row.Success, rate: rate})
	}
	summary.Flagged = len(bad)
	if len(bad) == 0 {
		return summary, nil
	}
	sort.Slice(bad, func(i, j int) bool {
		if bad[i].rate == bad[j].rate {
			return bad[i].total > bad[j].total
		}
		return bad[i].rate < bad[j].rate
	})

	lines := make([]string, 0, min(len(bad), healthDigestMaxRows))
	for _, item := range bad[:min(len(bad), healthDigestMaxRows)] {
		lines = append(lines, fmt.Sprintf("%s：成功率 %.0f%%（%d/%d）", item.name, item.rate*100, item.ok, item.total))
		if len(summary.Samples) < healthDigestMaxRows {
			summary.Samples = append(summary.Samples, item.name)
		}
	}
	if len(bad) > healthDigestMaxRows {
		lines = append(lines, fmt.Sprintf("其余 %d 个模型已省略", len(bad)-healthDigestMaxRows))
	}
	date := time.Now().Format("2006-01-02")
	body := fmt.Sprintf("过去 24 小时的模型健康摘要（样本数 ≥ %d、成功率低于 %.0f%%）：\n\n%s",
		healthDigestMinSamples, healthDigestAlertRate*100, strings.Join(lines, "\n"))
	summary.Notified = NotifyAdminsVars(dto.NotifyTypeHealthDigest, map[string]string{
		"summary": strings.Join(lines, "\n"),
		"date":    date,
	}, "每日模型健康摘要 · "+date, body)
	return summary, nil
}

// currentUsableModelsByUserGroup 按可用性口径算「每个用户组现在能用哪些模型」。
// 只看模型组的挂载（model_group_models），不看渠道实际可用性 —— 后者每分钟都在变，
// 拿来做"模型增减"通知会天天误报。
func currentUsableModelsByUserGroup() (map[string][]string, error) {
	groups, err := model.ListUserGroups()
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(groups))
	for _, userGroup := range groups {
		modelGroupNames := model.GetUserGroupModelGroupNames(userGroup)
		if len(modelGroupNames) == 0 {
			continue
		}
		var modelGroups []model.ModelGroup
		if err := model.DB.Where("name IN ? AND enabled = ?", modelGroupNames, true).Find(&modelGroups).Error; err != nil {
			return nil, err
		}
		set := map[string]bool{}
		for _, group := range modelGroups {
			names, err := model.GetModelGroupModelNames(group.Id)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				if trimmed := strings.TrimSpace(name); trimmed != "" {
					set[trimmed] = true
				}
			}
		}
		models := make([]string, 0, len(set))
		for name := range set {
			models = append(models, name)
		}
		sort.Strings(models)
		out[userGroup] = models
	}
	return out, nil
}

func modelSetDifference(before, after []string) []string {
	if len(before) == 0 {
		return nil
	}
	keep := make(map[string]bool, len(after))
	for _, name := range after {
		keep[name] = true
	}
	removed := make([]string, 0)
	for _, name := range before {
		if !keep[name] {
			removed = append(removed, name)
		}
	}
	sort.Strings(removed)
	return removed
}

func loadModelSnapshot() (map[string][]string, bool) {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[modelSnapshotOptionKey]
	common.OptionMapRWMutex.RUnlock()
	if strings.TrimSpace(raw) == "" {
		return nil, false
	}
	snapshot := map[string][]string{}
	if err := common.UnmarshalJsonStr(raw, &snapshot); err != nil {
		common.SysError(common.LogText("failed to parse model snapshot: %s", err.Error()))
		return nil, false
	}
	return snapshot, true
}

func saveModelSnapshot(snapshot map[string][]string) error {
	encoded, err := common.Marshal(snapshot)
	if err != nil {
		return err
	}
	return model.UpdateOption(modelSnapshotOptionKey, string(encoded))
}

// notifyModelRemoval 给该用户组下所有启用中的用户发一条站内消息（可选邮件由用户自己开）。
func notifyModelRemoval(userGroup string, removed []string) (int, error) {
	var users []model.User
	if err := model.DB.
		Select("id", "email", "notify_email", "setting").
		Where("`group` = ? AND status = ?", userGroup, common.UserStatusEnabled).
		Limit(modelChangeNotifyLimit).
		Find(&users).Error; err != nil {
		return 0, err
	}
	removedText := strings.Join(removed, ", ")
	body := fmt.Sprintf("以下模型已不再对你的分组（%s）开放：%s（共 %d 个）。\n\n如果你正在使用其中某个模型，请尽快把客户端或脚本切到别的模型。",
		userGroup, removedText, len(removed))
	vars := map[string]string{
		"group":   userGroup,
		"removed": removedText,
		"count":   fmt.Sprintf("%d", len(removed)),
	}
	sent := 0
	var firstErr error
	for _, user := range users {
		setting := user.GetSetting()
		if err := NotifyUser(user.Id, user.NotificationEmail(), setting,
			dto.NewNotify(dto.NotifyTypeModelChange, "你的可用模型有变化", body, nil).WithVars(vars)); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		sent++
	}
	return sent, firstErr
}
