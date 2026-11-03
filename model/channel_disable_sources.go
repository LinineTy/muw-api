// @muw-owned
//
// 渠道停用改为「谁在按着」的集合：一条渠道可能同时被账户自动控制、模型自动禁用规则
// 按着，每条自己放自己的手，全部松开渠道才真正启用。
//
// 与 status 的关系：status 仍是「渠道现在能不能用」的唯一判据（1 启用 / 2 手动 /
// 3 自动），这里只维护自动化来源的集合，并在集合变化时把它折算成 status。
// 人工停用（2）不在集合里 —— 自动化既不写也不摘，也不改它的原因。
package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const (
	// channelDisableSourcesKey other_info 里存放来源集合的键。
	channelDisableSourcesKey = "disable_sources"
	// channelAutomationOverrideKey 人工启用的时间戳：本轮条件命中期间不再按回。
	channelAutomationOverrideKey = "automation_override_at"
)

// ChannelDisableSourceAccount 账户侧来源的键（同一账户的套餐余量/手动规则共用）。
func ChannelDisableSourceAccount(accountId int) string {
	return fmt.Sprintf("account:%d", accountId)
}

// ChannelDisableSourceGuard 模型自动禁用规则的来源键（按规则区分，规则之间互不覆盖）。
func ChannelDisableSourceGuard(ruleId string) string {
	return "guard:" + ruleId
}

// ChannelDisableSources 当前按着这条渠道的自动化来源（来源 → 原因）。
func (channel *Channel) ChannelDisableSources() map[string]string {
	return parseChannelDisableSources(channel.GetOtherInfo()[channelDisableSourcesKey])
}

func parseChannelDisableSources(raw any) map[string]string {
	sources := make(map[string]string)
	switch value := raw.(type) {
	case map[string]string:
		for key, reason := range value {
			sources[key] = reason
		}
	case map[string]any:
		for key, reason := range value {
			sources[key] = fmt.Sprint(reason)
		}
	}
	return sources
}

// summarizeChannelDisableSources 给人看的一句话：多条按固定顺序用「；」连起来。
// 只用于 status_reason（公告、通知、列表 tooltip 都在读），判据永远是集合本身。
func summarizeChannelDisableSources(sources map[string]string) string {
	keys := make([]string, 0, len(sources))
	for key := range sources {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	reasons := make([]string, 0, len(keys))
	for _, key := range keys {
		reason := strings.TrimSpace(sources[key])
		if reason == "" {
			continue
		}
		reasons = append(reasons, reason)
	}
	return strings.Join(reasons, "；")
}

// SetChannelDisableSource 记录一条自动化停用理由。
//
// episodeStart 是本轮条件开始生效的时刻：人工启用的时间比它更晚时不再按回（人优先）。
// 0 表示不做这道判断（调用方确认人在此时不可能已经覆盖过）。
func SetChannelDisableSource(channelId int, source, reason string, episodeStart int64) bool {
	if channelId <= 0 || strings.TrimSpace(source) == "" {
		return false
	}
	lock := resolveChannelStateLock(channelId)
	lock.Lock()
	defer lock.Unlock()

	channel, err := GetChannelById(channelId, true)
	if err != nil || channel == nil {
		return false
	}
	// 人工停用的渠道归人管：自动化不写、不摘，也不改原因。
	if channel.Status == common.ChannelStatusManuallyDisabled {
		return false
	}
	info := channel.GetOtherInfo()
	if episodeStart > 0 {
		if overriddenAt, ok := int64FromOtherInfo(info[channelAutomationOverrideKey]); ok && overriddenAt >= episodeStart {
			return false
		}
	}
	sources := parseChannelDisableSources(info[channelDisableSourcesKey])
	if current, ok := sources[source]; ok && current == reason &&
		channel.Status == common.ChannelStatusAutoDisabled {
		return false
	}
	sources[source] = reason
	return applyChannelDisableSources(channel, info, sources)
}

// ClearChannelDisableSource 摘掉一条自动化停用理由；集合空了才把渠道启用。
func ClearChannelDisableSource(channelId int, source string) bool {
	if channelId <= 0 || source == "" {
		return false
	}
	lock := resolveChannelStateLock(channelId)
	lock.Lock()
	defer lock.Unlock()

	channel, err := GetChannelById(channelId, true)
	if err != nil || channel == nil {
		return false
	}
	if channel.Status == common.ChannelStatusManuallyDisabled {
		return false
	}
	info := channel.GetOtherInfo()
	sources := parseChannelDisableSources(info[channelDisableSourcesKey])
	if _, ok := sources[source]; !ok {
		return false
	}
	delete(sources, source)
	return applyChannelDisableSources(channel, info, sources)
}

// ChannelDisableSourcesByChannel 批量读来源集合（对账用：一次查完所有自动停用的渠道）。
func ChannelDisableSourcesByChannel() (map[int]map[string]string, error) {
	var channels []*Channel
	if err := DB.Select("id", "status", "other_info").
		Where("status = ?", common.ChannelStatusAutoDisabled).
		Find(&channels).Error; err != nil {
		return nil, err
	}
	out := make(map[int]map[string]string, len(channels))
	for _, channel := range channels {
		sources := channel.ChannelDisableSources()
		if len(sources) > 0 {
			out[channel.Id] = sources
		}
	}
	return out, nil
}

// EnableChannelManually 人工启用：清掉全部自动化理由，并记下覆盖时间 —— 本轮条件
// 命中期间自动化不再把这条渠道按回去（条件解除后再命中才重新按上）。
func EnableChannelManually(channelId int) bool {
	return enableChannelManually(channelId, "manual operation")
}

// EnableChannelManuallyWithReason 同 EnableChannelManually，审计文案由调用方给。
func EnableChannelManuallyWithReason(channelId int, reason string) bool {
	return enableChannelManually(channelId, reason)
}

func enableChannelManually(channelId int, reason string) bool {
	if channelId <= 0 {
		return false
	}
	lock := resolveChannelStateLock(channelId)
	lock.Lock()
	defer lock.Unlock()

	channel, err := GetChannelById(channelId, true)
	if err != nil || channel == nil {
		return false
	}
	info := channel.GetOtherInfo()
	_, hadSources := info[channelDisableSourcesKey]
	if channel.Status == common.ChannelStatusEnabled && !hadSources {
		// 已经是启用的干净渠道：只补覆盖时间没有意义，保持原样。
		return false
	}
	delete(info, channelDisableSourcesKey)
	info[channelAutomationOverrideKey] = common.GetTimestamp()
	info["status_reason"] = reason
	info["status_time"] = common.GetTimestamp()
	channel.SetOtherInfo(info)
	channel.Status = common.ChannelStatusEnabled
	if err := channel.saveStatusState(); err != nil {
		common.SysLog(common.LogText("failed to enable channel manually: channel_id=%d, error=%v", channelId, err))
		return false
	}
	CacheUpdateChannelStatus(channel.Id, channel.Status)
	if err := UpdateAbilityStatus(channel.Id, true); err != nil {
		common.SysLog(common.LogText("failed to update ability status: channel_id=%d, error=%v", channel.Id, err))
	}
	return true
}

// applyChannelDisableSources 把来源集合折算成 status / status_reason 并落库。
// 调用方必须持有该渠道的状态锁。
func applyChannelDisableSources(channel *Channel, info map[string]any, sources map[string]string) bool {
	if sources == nil {
		sources = map[string]string{}
	}
	target := common.ChannelStatusEnabled
	if len(sources) > 0 {
		target = common.ChannelStatusAutoDisabled
	}
	statusChanged := channel.Status != target
	if len(sources) == 0 {
		delete(info, channelDisableSourcesKey)
	} else {
		info[channelDisableSourcesKey] = sources
	}
	info["status_reason"] = summarizeChannelDisableSources(sources)
	if statusChanged || channel.Status != target {
		info["status_time"] = common.GetTimestamp()
	}
	channel.SetOtherInfo(info)
	channel.Status = target
	if err := channel.saveStatusState(); err != nil {
		common.SysLog(common.LogText("failed to save channel disable sources: channel_id=%d, error=%v", channel.Id, err))
		return false
	}
	CacheUpdateChannelStatus(channel.Id, target)
	if err := UpdateAbilityStatus(channel.Id, target == common.ChannelStatusEnabled); err != nil {
		common.SysLog(common.LogText("failed to update ability status: channel_id=%d, error=%v", channel.Id, err))
	}
	return true
}

func int64FromOtherInfo(raw any) (int64, bool) {
	switch value := raw.(type) {
	case int64:
		return value, true
	case int:
		return int64(value), true
	case float64:
		return int64(value), true
	case string:
		var parsed int64
		if _, err := fmt.Sscanf(value, "%d", &parsed); err == nil {
			return parsed, true
		}
	}
	return 0, false
}
