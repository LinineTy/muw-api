// @muw-owned
package model

import (
	"sync"
	"time"
)

// 上游限流的短冷却：同一条渠道连续吃到 N 次 429，就在接下来 T 秒里把它从候选里摘掉。
// 目的不是惩罚渠道，而是别让已经被限流的那条渠道继续挨刀——冷却期满它自动回到候选，
// 不需要任何后台任务。
const (
	channelRateLimitCooldownStreak  = 3
	channelRateLimitCooldownSeconds = 30
)

var (
	channelCooldownLock sync.Mutex
	// channelCooldownNow 取当前时间；单测替换它来验证冷却到期，生产恒为 time.Now。
	channelCooldownNow  = time.Now
	channelCooldownTill = map[int]int64{} // channelID -> 冷却截止(unix 秒)
	channelRateStreak   = map[int]int{}   // channelID -> 连续 429 次数
)

// NoteChannelRateLimited 记一次上游限流；连续命中达到阈值就进入冷却。
func NoteChannelRateLimited(channelID int) {
	if channelID <= 0 {
		return
	}
	channelCooldownLock.Lock()
	defer channelCooldownLock.Unlock()
	channelRateStreak[channelID]++
	if channelRateStreak[channelID] >= channelRateLimitCooldownStreak {
		channelCooldownTill[channelID] = channelCooldownNow().Unix() + channelRateLimitCooldownSeconds
		channelRateStreak[channelID] = 0
	}
}

// NoteChannelSuccess 渠道成功一次就清掉连击，下次限流重新计数。
func NoteChannelSuccess(channelID int) {
	if channelID <= 0 {
		return
	}
	channelCooldownLock.Lock()
	defer channelCooldownLock.Unlock()
	delete(channelRateStreak, channelID)
	delete(channelCooldownTill, channelID)
}

// channelCoolingDown 该渠道当前是否在限流冷却期内。
func channelCoolingDown(channelID int) bool {
	channelCooldownLock.Lock()
	defer channelCooldownLock.Unlock()
	till, ok := channelCooldownTill[channelID]
	if !ok {
		return false
	}
	if channelCooldownNow().Unix() >= till {
		delete(channelCooldownTill, channelID)
		return false
	}
	return true
}

// skipCoolingDownChannels 去掉处于冷却期的渠道；若全都在冷却则保持原样——宁可试一次，
// 也不要让用户拿到"无可用渠道"。只有一个候选时直接返回，省一次加锁。
func skipCoolingDownChannels(ids []int) []int {
	if len(ids) <= 1 {
		return ids
	}
	kept := make([]int, 0, len(ids))
	for _, id := range ids {
		if !channelCoolingDown(id) {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return ids
	}
	return kept
}

// skipCoolingDownAbilities 与 skipCoolingDownChannels 同义，给不走内存缓存的选路路径用。
func skipCoolingDownAbilities(abilities []Ability) []Ability {
	if len(abilities) <= 1 {
		return abilities
	}
	ids := make([]int, 0, len(abilities))
	for _, ability := range abilities {
		ids = append(ids, ability.ChannelId)
	}
	kept := skipCoolingDownChannels(ids)
	if len(kept) == len(abilities) {
		return abilities
	}
	keep := make(map[int]struct{}, len(kept))
	for _, id := range kept {
		keep[id] = struct{}{}
	}
	out := make([]Ability, 0, len(kept))
	for _, ability := range abilities {
		if _, ok := keep[ability.ChannelId]; ok {
			out = append(out, ability)
		}
	}
	return out
}

// resetChannelCooldowns 清空冷却状态，只给单测用。
// 不要接进 InitChannelCache：缓存每轮同步都会重建，接上去等于把手里的冷却一次次抹掉
// （冷却本来就是短时的、只活在这个进程的内存里）。
func resetChannelCooldowns() {
	channelCooldownLock.Lock()
	defer channelCooldownLock.Unlock()
	channelCooldownTill = map[int]int64{}
	channelRateStreak = map[int]int{}
}
