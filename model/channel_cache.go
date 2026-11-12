package model

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

var group2model2channels map[string]map[string][]int // enabled channel
var channelsIDM map[int]*Channel                     // all channels include disabled
// channel2advancedCustomConfig caches parsed Advanced Custom (type 58) configs so
// path-aware selection avoids re-parsing JSON per request. Refreshed on full sync.
var channel2advancedCustomConfig map[int]*kitdto.AdvancedCustomConfig
var channelSyncLock sync.RWMutex

func InitChannelCache() {
	if !common.MemoryCacheEnabled {
		InvalidatePricingCache()
		rebuildTaskAliasView()
		return
	}
	newChannelId2channel := make(map[int]*Channel)
	newChannel2advancedCustomConfig := make(map[int]*kitdto.AdvancedCustomConfig)
	var channels []*Channel
	DB.Find(&channels)
	// 渠道内模型级禁用/上下文覆盖：批量加载一次，挂到每个渠道对象上。
	// 展开 Group×Models 索引时跳过禁用模型，保证缓存路径与 abilities(DB) 路径一致。
	disabledByChannel, contextByChannel := LoadAllChannelModelSettings()
	// 账户挂载：共享账户的渠道持有同一 *Account 指针（多 key 轮询状态/启停/
	// 余额跨渠道一致）。挂载失败回退 legacy 渠道列降级。
	_ = loadChannelsAccounts(channels)
	for _, channel := range channels {
		newChannelId2channel[channel.Id] = channel
		if dis, ok := disabledByChannel[channel.Id]; ok {
			channel.DisabledModels = dis
		}
		if ctx, ok := contextByChannel[channel.Id]; ok {
			channel.ModelContextWindows = ctx
		}
		if channel.Type == constant.ChannelTypeAdvancedCustom {
			if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
				newChannel2advancedCustomConfig[channel.Id] = config
			}
		}
	}
	// 选路索引的来源：优先 channel_model_assignments（可逐渠道逐模型开关），
	// 新表不可用或还没有数据时回退旧路径（channels.group × models）——
	// 否则回填未完成时会把整站选路清空。
	newGroup2model2channels := make(map[string]map[string][]int)
	if index, ok := LoadAssignmentIndex(); ok {
		for group, model2channels := range index {
			out := make(map[string][]int, len(model2channels))
			for model, ids := range model2channels {
				kept := make([]int, 0, len(ids))
				for _, id := range ids {
					channel, exists := newChannelId2channel[id]
					if !exists || channel.Status != common.ChannelStatusEnabled {
						continue
					}
					// 渠道内被单独禁用的模型不进入选路索引
					if channel.DisabledModels[model] {
						continue
					}
					kept = append(kept, id)
				}
				if len(kept) > 0 {
					out[model] = kept
				}
			}
			if len(out) > 0 {
				newGroup2model2channels[group] = out
			}
		}
	} else {
		var abilities []*Ability
		DB.Find(&abilities)
		groups := make(map[string]bool)
		for _, ability := range abilities {
			groups[ability.Group] = true
		}
		for group := range groups {
			newGroup2model2channels[group] = make(map[string][]int)
		}
		for _, channel := range channels {
			if channel.Status != common.ChannelStatusEnabled {
				continue // skip disabled channels
			}
			groups := strings.SplitSeq(channel.Group, ",")
			for group := range groups {
				models := channel.GetModels()
				for _, model := range models {
					// 渠道内被单独禁用的模型不进入选路索引
					if channel.DisabledModels[model] {
						continue
					}
					if _, ok := newGroup2model2channels[group][model]; !ok {
						newGroup2model2channels[group][model] = make([]int, 0)
					}
					newGroup2model2channels[group][model] = append(newGroup2model2channels[group][model], channel.Id)
				}
			}
		}
		common.SysLog("[model-group] 分配表不可用，选路索引回退旧路径（channels.group × models）")
	}

	// sort by priority
	for group, model2channels := range newGroup2model2channels {
		for model, channels := range model2channels {
			sort.Slice(channels, func(i, j int) bool {
				return newChannelId2channel[channels[i]].GetPriority() > newChannelId2channel[channels[j]].GetPriority()
			})
			newGroup2model2channels[group][model] = channels
		}
	}

	channelSyncLock.Lock()
	group2model2channels = newGroup2model2channels
	//channelsIDM = newChannelId2channel
	for i, channel := range newChannelId2channel {
		if channel.ChannelInfo.IsMultiKey {
			channel.Keys = channel.GetKeys()
			if channel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
				if oldChannel, ok := channelsIDM[i]; ok {
					// 存在旧的渠道，如果是多key且轮询，保留轮询索引信息
					if oldChannel.ChannelInfo.IsMultiKey && oldChannel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
						channel.ChannelInfo.MultiKeyPollingIndex = oldChannel.ChannelInfo.MultiKeyPollingIndex
					}
				}
			}
		}
	}
	channelsIDM = newChannelId2channel
	channel2advancedCustomConfig = newChannel2advancedCustomConfig
	channelSyncLock.Unlock()
	// Lock ordering: InvalidatePricingCache acquires updatePricingLock, and
	// GetPricing (holding updatePricingLock) nests channelSyncLock.RLock via
	// loadPricingAdvancedCustomConfigs. channelSyncLock MUST be released before
	// invalidating the pricing cache, otherwise the reversed order deadlocks.
	InvalidatePricingCache()
	rebuildTaskAliasView()
	common.SysLog(common.LogText("channels synced from database"))
}

func SyncChannelCache(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		common.SysLog(common.LogText("syncing channels from database"))
		InitChannelCache()
		// 用户 × 渠道禁用是进程内索引：多实例部署靠这一轮同步，
		// 否则在 A 实例加的规则永远不会在 B 实例生效。
		if err := RefreshUserChannelBlockCache(); err != nil {
			common.SysLog(common.LogText("failed to sync user channel blocks") + ": " + err.Error())
		}
	}
}

// SetChannelSelectionIndexForTest 单测专用：直接替换选路索引，供不依赖模型组分配表的用例使用。
func SetChannelSelectionIndexForTest(channels map[int]*Channel, group2model map[string]map[string][]int) {
	channelSyncLock.Lock()
	defer channelSyncLock.Unlock()
	if channels == nil {
		channels = map[int]*Channel{}
	}
	if group2model == nil {
		group2model = map[string]map[string][]int{}
	}
	channelsIDM = channels
	group2model2channels = group2model
}

// blockedChannelsForSelectionFromDB 不开内存缓存时（缓存索引为空）的兜底：
// 直接查 abilities 得到本组本模型的候选渠道，再与禁用集合求交集。
func blockedChannelsForSelectionFromDB(group, modelName string, blockedIds []int) []*Channel {
	candidates := make([]int, 0)
	if DB != nil {
		_ = DB.Model(&Ability{}).
			Where("`group` = ? AND model = ? AND enabled = ?", group, modelName, true).
			Pluck("channel_id", &candidates).Error
		if len(candidates) == 0 {
			_ = DB.Model(&Ability{}).
				Where("`group` = ? AND model = ? AND enabled = ?", group, ratio_setting.RoutingMatchModelName(modelName), true).
				Pluck("channel_id", &candidates).Error
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	candidateSet := make(map[int]struct{}, len(candidates))
	for _, id := range candidates {
		candidateSet[id] = struct{}{}
	}
	out := make([]*Channel, 0, len(blockedIds))
	for _, channelId := range blockedIds {
		if _, ok := candidateSet[channelId]; !ok {
			continue
		}
		if channel, err := GetChannelById(channelId, true); err == nil && channel != nil {
			out = append(out, channel)
		}
	}
	return out
}

// BlockedChannelsForSelection 该用户在本次选路的候选里被拿掉了哪些渠道。
// 只为决策留痕用：命中时补一条 skip 事件，读日志才不会以为"渠道根本不存在"。
func BlockedChannelsForSelection(group, modelName string, blockedIds []int) []*Channel {
	if len(blockedIds) == 0 {
		return nil
	}
	if !common.MemoryCacheEnabled {
		return blockedChannelsForSelectionFromDB(group, modelName, blockedIds)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()
	candidates := group2model2channels[group][modelName]
	if len(candidates) == 0 {
		candidates = group2model2channels[group][ratio_setting.RoutingMatchModelName(modelName)]
	}
	if len(candidates) == 0 {
		return nil
	}
	candidateSet := make(map[int]struct{}, len(candidates))
	for _, channelId := range candidates {
		candidateSet[channelId] = struct{}{}
	}
	out := make([]*Channel, 0, len(blockedIds))
	for _, channelId := range blockedIds {
		if _, ok := candidateSet[channelId]; !ok {
			continue
		}
		if channel, ok := channelsIDM[channelId]; ok && channel != nil {
			out = append(out, channel)
		}
	}
	return out
}

func GetRandomSatisfiedChannel(
	group string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
) (*Channel, error) {
	// if memory cache is disabled, get channel directly from database
	if !common.MemoryCacheEnabled {
		return GetChannel(group, model, retry, filters)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	// First, try to find channels with the exact model name.
	channels, _ := filterCandidateIDs(group2model2channels[group][model], model, filters)

	// If no channels found, try to find channels with the normalized model name.
	if len(channels) == 0 {
		normalizedModel := ratio_setting.RoutingMatchModelName(model)
		channels, _ = filterCandidateIDs(group2model2channels[group][normalizedModel], model, filters)
	}

	if len(channels) == 0 {
		return nil, nil
	}

	if len(channels) == 1 {
		if channel, ok := channelsIDM[channels[0]]; ok {
			return channel, nil
		}
		return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channels[0])
	}

	uniquePriorities := make(map[int]bool)
	for _, channelId := range channels {
		if channel, ok := channelsIDM[channelId]; ok {
			uniquePriorities[int(channel.GetPriority())] = true
		} else {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
	}
	var sortedUniquePriorities []int
	for priority := range uniquePriorities {
		sortedUniquePriorities = append(sortedUniquePriorities, priority)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(sortedUniquePriorities)))

	if retry >= len(uniquePriorities) {
		retry = len(uniquePriorities) - 1
	}
	targetPriority := int64(sortedUniquePriorities[retry])

	// get the priority for the given retry number
	var sumWeight = 0
	var targetChannels []*Channel
	for _, channelId := range channels {
		if channel, ok := channelsIDM[channelId]; ok {
			if channel.GetPriority() == targetPriority {
				sumWeight += channel.GetWeight()
				targetChannels = append(targetChannels, channel)
			}
		} else {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
	}

	// 冷却只在同一优先级档内摘：档位结构固定，重试序号不会因冷却前移，
	// 主渠道 / 备选 / 兜底的顺序保持不变；整档都在冷却时保持原样，宁可试一次。
	if filtered := skipCoolingDownChannelObjects(targetChannels); len(filtered) != len(targetChannels) {
		targetChannels = filtered
		sumWeight = 0
		for _, channel := range targetChannels {
			sumWeight += channel.GetWeight()
		}
	}

	if len(targetChannels) == 0 {
		return nil, errors.New(fmt.Sprintf("no channel found, group: %s, model: %s, priority: %d", group, model, targetPriority))
	}

	// smoothing factor and adjustment
	smoothingFactor := 1
	smoothingAdjustment := 0

	if sumWeight == 0 {
		// when all channels have weight 0, set sumWeight to the number of channels and set smoothing adjustment to 100
		// each channel's effective weight = 100
		sumWeight = len(targetChannels) * 100
		smoothingAdjustment = 100
	} else if sumWeight/len(targetChannels) < 10 {
		// when the average weight is less than 10, set smoothing factor to 100
		smoothingFactor = 100
	}

	// Calculate the total weight of all channels up to endIdx
	totalWeight := sumWeight * smoothingFactor

	// Generate a random value in the range [0, totalWeight)
	randomWeight := rand.Intn(totalWeight)

	// Find a channel based on its weight
	for _, channel := range targetChannels {
		randomWeight -= channel.GetWeight()*smoothingFactor + smoothingAdjustment
		if randomWeight < 0 {
			return channel, nil
		}
	}
	// return null if no channel is not found
	return nil, errors.New("channel not found")
}

func CacheGetChannel(id int) (*Channel, error) {
	if !common.MemoryCacheEnabled {
		return GetChannelById(id, true)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return c, nil
}

func CacheGetChannelInfo(id int) (*ChannelInfo, error) {
	if !common.MemoryCacheEnabled {
		channel, err := GetChannelById(id, true)
		if err != nil {
			return nil, err
		}
		return channel.effectiveChannelInfo(), nil
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return c.effectiveChannelInfo(), nil
}

func CacheUpdateChannelStatus(id int, status int) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	defer channelSyncLock.Unlock()
	if channel, ok := channelsIDM[id]; ok {
		channel.Status = status
	}
	if status != common.ChannelStatusEnabled {
		// delete the channel from group2model2channels
		for group, model2channels := range group2model2channels {
			for model, channels := range model2channels {
				for i, channelId := range channels {
					if channelId == id {
						// remove the channel from the slice
						group2model2channels[group][model] = append(channels[:i], channels[i+1:]...)
						break
					}
				}
			}
		}
	}
}

func CacheUpdateChannel(channel *Channel) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	if channel == nil {
		channelSyncLock.Unlock()
		return
	}

	if channelsIDM == nil {
		channelsIDM = make(map[int]*Channel)
	}
	if oldChannel, ok := channelsIDM[channel.Id]; ok {
		logger.LogDebug(nil, "CacheUpdateChannel before: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, oldChannel.ChannelInfo.MultiKeyPollingIndex)
	}
	channelsIDM[channel.Id] = channel
	if channel2advancedCustomConfig == nil {
		channel2advancedCustomConfig = make(map[int]*kitdto.AdvancedCustomConfig)
	}
	delete(channel2advancedCustomConfig, channel.Id)
	if channel.Type == constant.ChannelTypeAdvancedCustom {
		if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
			channel2advancedCustomConfig[channel.Id] = config
		}
	}
	logger.LogDebug(nil, "CacheUpdateChannel after: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, channel.ChannelInfo.MultiKeyPollingIndex)
	// Lock ordering: do NOT hold channelSyncLock while calling
	// InvalidatePricingCache. GetPricing acquires updatePricingLock first and then
	// channelSyncLock.RLock (via loadPricingAdvancedCustomConfigs); acquiring
	// updatePricingLock while holding channelSyncLock would be an AB-BA deadlock.
	channelSyncLock.Unlock()
	InvalidatePricingCache()
}
