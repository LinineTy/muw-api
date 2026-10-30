// @muw-owned
// 渠道目标的自动禁用：时段窗口内或编码套餐余量超阈值时，**真的**把渠道置为自动
// 停用，窗口结束/余量回落再恢复。
//
// 只恢复自己停的那些：手动停用、relay 错误停用的渠道一律不碰 —— 判据是
// status_reason 是否带本功能的前缀，与账户自动启停同一套「谁停的谁恢复」规矩。
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/model_guard"
)

const (
	// modelGuardChannelReason 渠道被规则停用时写进 status_reason 的前缀。
	modelGuardChannelReason = "模型自动禁用："
	// modelGuardChannelInterval 对账间隔。窗口粒度是分钟，30 秒足够跟手，
	// 代价只是一次内存判定 + 一条按状态的查询。
	modelGuardChannelInterval = 30 * time.Second
)

// StartModelGuardChannelReconciler 启动渠道规则对账（只在主节点跑）。
func StartModelGuardChannelReconciler() {
	if !common.IsMasterNode {
		return
	}
	go func() {
		ReconcileModelGuardChannels(context.Background())
		ticker := time.NewTicker(modelGuardChannelInterval)
		defer ticker.Stop()
		for range ticker.C {
			ReconcileModelGuardChannels(context.Background())
		}
	}()
}

// ReconcileModelGuardChannels 把渠道调成「此刻规则要求的样子」。
//
// 幂等：状态已经对就不写库；没有渠道规则且自己也没停过任何渠道时直接返回。
func ReconcileModelGuardChannels(ctx context.Context) {
	rules := model_guard.ChannelRules()
	now := time.Now()
	blocked := make(map[int]model_guard.Rule, len(rules))
	for _, rule := range rules {
		if !channelRuleBlocks(rule, now) {
			continue
		}
		for _, id := range rule.Channels {
			if _, exists := blocked[id]; !exists {
				blocked[id] = rule
			}
		}
	}

	var ours []*model.Channel
	if err := model.DB.
		Select("id", "name", "status", "other_info").
		Where("status = ?", common.ChannelStatusAutoDisabled).
		Find(&ours).Error; err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("model guard: list auto-disabled channels failed: %v", err))
		return
	}
	mine := make(map[int]*model.Channel, len(ours))
	for _, channel := range ours {
		if strings.HasPrefix(channelReason(channel), modelGuardChannelReason) {
			mine[channel.Id] = channel
		}
	}
	if len(rules) == 0 && len(mine) == 0 {
		return
	}

	changed := false
	for id, rule := range blocked {
		channel, err := model.GetChannelById(id, false)
		if err != nil || channel == nil {
			continue
		}
		// 手动停用的保持原状态原原因：自动控制不覆盖运营的意图
		if channel.Status == common.ChannelStatusManuallyDisabled {
			continue
		}
		// 已经是本功能停的，不要每 30 秒重写一次原因（会把「哪条规则停的」冲掉）
		if channel.Status == common.ChannelStatusAutoDisabled &&
			strings.HasPrefix(channelReason(channel), modelGuardChannelReason) {
			continue
		}
		reason := modelGuardChannelReason + ruleLabel(rule)
		if model.UpdateChannelStatus(channel.Id, "", common.ChannelStatusAutoDisabled, reason) {
			changed = true
			logger.LogInfo(ctx, fmt.Sprintf(
				"model guard: channel %s (#%d) disabled by rule %s",
				channel.Name, channel.Id, ruleLabel(rule)))
			if shouldCloseActiveWebSocketsAfterDisable(channel.Id) {
				CloseActiveWebSocketsForChannel(channel.Id, ChannelDisabledCloseReason)
			}
		}
	}

	for id, channel := range mine {
		if _, still := blocked[id]; still {
			continue
		}
		if model.UpdateChannelStatus(id, "", common.ChannelStatusEnabled, "") {
			changed = true
			logger.LogInfo(ctx, fmt.Sprintf(
				"model guard: channel %s (#%d) restored", channel.Name, id))
		}
	}

	if changed {
		model.InitChannelCache()
	}
}

// ChannelRuleActive 渠道规则此刻是否生效（界面显示「拦截中 / 已放行」用）。
func ChannelRuleActive(rule model_guard.Rule) bool {
	return channelRuleBlocks(rule, time.Now())
}

// channelRuleBlocks 这条渠道规则此刻是否生效。
func channelRuleBlocks(rule model_guard.Rule, now time.Time) bool {
	switch rule.When.Type {
	case model_guard.TypeTime:
		matched, _ := rule.CoversNow(now)
		return matched
	case model_guard.TypeQuota:
		entry, ok := loadQuotaGuardState(rule.Id)
		return ok && entry.Firing
	default:
		return false
	}
}

func channelReason(channel *model.Channel) string {
	if channel == nil {
		return ""
	}
	return fmt.Sprint(channel.GetOtherInfo()["status_reason"])
}

func ruleLabel(rule model_guard.Rule) string {
	if note := strings.TrimSpace(rule.Note); note != "" {
		return note
	}
	return rule.Id
}
