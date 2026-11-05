// @muw-owned
// 渠道目标的自动禁用：时段窗口内把渠道停掉，窗口结束再放行。
//
// 停用改成「谁在按着」的集合（见 model/channel_disable_sources.go）：本功能只写、
// 只摘自己的 guard:<ruleId> 那一条 —— 账户自动控制按着的那条不会被它放掉，反过来
// 它也不会因为别人先停过就写不进自己的理由。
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
	// modelGuardSourcePrefix 本功能在渠道停用来源里的键前缀。
	modelGuardSourcePrefix = "guard:"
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
// 幂等：已经按着的规则不重复写库；没有渠道规则且自己也没按着任何渠道时直接返回。
func ReconcileModelGuardChannels(ctx context.Context) {
	rules := model_guard.ChannelRules()
	now := time.Now()
	blocked := make(map[int]model_guard.Rule, len(rules))
	for _, rule := range rules {
		// 余量规则不停整条渠道：它按「账户 × 模型」在选路上跳过（ModelGuardSkipsAccount），
		// 同一渠道上还有额度的账户照常服务。只有时段规则是纯渠道条件，才整条停。
		if rule.When.Type != model_guard.TypeTime {
			continue
		}
		if !channelRuleBlocks(rule, now) {
			continue
		}
		for _, id := range rule.Channels {
			if _, exists := blocked[id]; !exists {
				blocked[id] = rule
			}
		}
	}

	owned, err := model.ChannelDisableSourcesByChannel()
	if err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("model guard: list auto-disabled channels failed: %v", err))
		return
	}
	// 只看自己按着的那几条：来源键带 guard: 前缀。
	guardOwned := make(map[int]map[string]string)
	for id, sources := range owned {
		for source, reason := range sources {
			if !strings.HasPrefix(source, modelGuardSourcePrefix) {
				continue
			}
			if guardOwned[id] == nil {
				guardOwned[id] = make(map[string]string)
			}
			guardOwned[id][source] = reason
		}
	}
	if len(rules) == 0 && len(guardOwned) == 0 {
		return
	}

	changed := false
	handled := make(map[int]bool, len(blocked))
	for id, rule := range blocked {
		channel, err := model.GetChannelById(id, false)
		if err != nil || channel == nil {
			continue
		}
		// 手动停用的保持原状态原原因：自动控制不覆盖运营的意图
		if channel.Status == common.ChannelStatusManuallyDisabled {
			continue
		}
		desired := model.ChannelDisableSourceGuard(rule.Id)
		if model.SetChannelDisableSource(id, desired, modelGuardChannelReason+ruleLabel(rule), guardEpisodeStart(rule, now)) {
			changed = true
			logger.LogInfo(ctx, fmt.Sprintf(
				"model guard: channel %s (#%d) disabled by rule %s",
				channel.Name, channel.Id, ruleLabel(rule)))
			if shouldCloseActiveWebSocketsAfterDisable(channel.Id) {
				CloseActiveWebSocketsForChannel(channel.Id, ChannelDisabledCloseReason)
			}
		}
		handled[id] = true
		// 同一条渠道上别的规则（或旧版迁移留下的占位）按着的那条要摘掉：
		// 一条渠道此刻只认一条规则，否则规则换人之后旧的永远放不开。
		for source := range guardOwned[id] {
			if source == desired {
				continue
			}
			if model.ClearChannelDisableSource(id, source) {
				changed = true
				logger.LogInfo(ctx, fmt.Sprintf(
					"model guard: stale source %s released on channel #%d", source, id))
			}
		}
	}

	for id, sources := range guardOwned {
		if handled[id] {
			continue
		}
		for source := range sources {
			if model.ClearChannelDisableSource(id, source) {
				changed = true
				logger.LogInfo(ctx, fmt.Sprintf("model guard: channel #%d released (no rule faces it now)", id))
			}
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

// guardEpisodeStart 本轮条件开始生效的时刻，用来判断人工启用是否晚于它
// （晚于就不再按回 —— 人优先，直到条件解除后重新命中）。
func guardEpisodeStart(rule model_guard.Rule, now time.Time) int64 {
	switch rule.When.Type {
	case model_guard.TypeTime:
		start := rule.WindowStart(now)
		if start.IsZero() {
			return 0
		}
		return start.Unix()
	case model_guard.TypeQuota:
		return quotaRuleFiredAt(rule.Id)
	default:
		return 0
	}
}

func channelReason(channel *model.Channel) string {
	if channel == nil {
		return ""
	}
	return fmt.Sprint(channel.GetOtherInfo()["status_reason"])
}

// AttachChannelGuardRules 给渠道列表标出「哪些启用中的渠道规则点名了它」。
// 只看规则的目标渠道（rule.Channels），不看此刻是否在时段内：列表上的标记要稳定。
func AttachChannelGuardRules(channels []*model.Channel) {
	rules := model_guard.ChannelRules()
	if len(rules) == 0 {
		return
	}
	for _, channel := range channels {
		if channel == nil {
			continue
		}
		for _, rule := range rules {
			if !rule.CoversChannel(channel.Id) {
				continue
			}
			channel.GuardRules = append(channel.GuardRules, model.ChannelGuardRule{
				Id:    rule.Id,
				Label: ruleLabel(rule),
			})
		}
	}
}

func ruleLabel(rule model_guard.Rule) string {
	if note := strings.TrimSpace(rule.Note); note != "" {
		return note
	}
	return rule.Id
}
