// @muw-owned
package model

import (
	"fmt"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"

	"gorm.io/gorm"
)

// 四层限速的读取与缓存。
// 取严口径：一次请求命中的所有维度取**最严**（每个指标各取最小非零值，0 = 不限）。
// 计数口径：渠道 × 模型 = 全站共享一个桶；模型组 / 用户 / 用户×模型组 = 各自计数。

var (
	rateLimitCacheLock    sync.RWMutex
	limitByModelGroup     map[string][2]int // 模型组名 → {rpm, qps}
	limitByUser           map[int][2]int    // 用户
	limitByUserModelGroup map[[2]int][2]int // {userId, 模型组 id}
	limitByChannelModel   map[string][2]int // "channelId\x00model"
	limitModelGroupIds    map[string]int    // 组名 → id（热路径要用，不能查库）
)

func strictestPair(a, b [2]int) [2]int {
	out := a
	for i := 0; i < 2; i++ {
		if b[i] <= 0 {
			continue
		}
		if out[i] == 0 || b[i] < out[i] {
			out[i] = b[i]
		}
	}
	return out
}

// RefreshRateLimitCache 重建限速缓存。启动时与任何一次改动后调用。
func RefreshRateLimitCache() error {
	if DB == nil || !DB.Migrator().HasTable(&RateLimit{}) {
		return nil
	}
	var rows []RateLimit
	if err := DB.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return err
	}
	var groups []ModelGroup
	if err := DB.Find(&groups).Error; err != nil {
		return err
	}
	byName := make(map[string]int, len(groups))
	byId := make(map[int]string, len(groups))
	for _, g := range groups {
		byName[g.Name] = g.Id
		byId[g.Id] = g.Name
	}
	byModelGroup := map[string][2]int{}
	byUser := map[int][2]int{}
	byUserModelGroup := map[[2]int][2]int{}
	byChannelModel := map[string][2]int{}
	for _, r := range rows {
		pair := [2]int{r.Rpm, r.Qps}
		switch r.Scope {
		case RateLimitScopeModelGroup:
			name, ok := byId[r.ModelGroupId]
			if !ok {
				continue
			}
			byModelGroup[name] = strictestPair(byModelGroup[name], pair)
		case RateLimitScopeUser:
			byUser[r.UserId] = strictestPair(byUser[r.UserId], pair)
		case RateLimitScopeUserModelGroup:
			key := [2]int{r.UserId, r.ModelGroupId}
			byUserModelGroup[key] = strictestPair(byUserModelGroup[key], pair)
		case RateLimitScopeChannelModel:
			if r.ChannelId <= 0 || r.ModelName == "" {
				continue
			}
			key := fmt.Sprintf("%d\x00%s", r.ChannelId, r.ModelName)
			byChannelModel[key] = strictestPair(byChannelModel[key], pair)
		}
	}
	rateLimitCacheLock.Lock()
	limitByModelGroup, limitByUser, limitByUserModelGroup, limitByChannelModel =
		byModelGroup, byUser, byUserModelGroup, byChannelModel
	limitModelGroupIds = byName
	rateLimitCacheLock.Unlock()
	return nil
}

// EffectiveUserRateLimit 用户这一次请求受的额度：用户 / 用户×模型组 / 模型组 三层取最严。
func EffectiveUserRateLimit(userId int, modelGroupName string) (rpm, qps int) {
	rateLimitCacheLock.RLock()
	defer rateLimitCacheLock.RUnlock()
	pair := limitByUser[userId]
	if modelGroupName != "" {
		pair = strictestPair(pair, limitByModelGroup[modelGroupName])
		if groupId, ok := limitModelGroupIds[modelGroupName]; ok {
			pair = strictestPair(pair, limitByUserModelGroup[[2]int{userId, groupId}])
		}
	}
	return pair[0], pair[1]
}

// EffectiveChannelModelRateLimit 渠道 × 模型：**全站共享**一个桶（保护上游）。
func EffectiveChannelModelRateLimit(channelId int, modelName string) (rpm, qps int) {
	if channelId <= 0 || modelName == "" {
		return 0, 0
	}
	rateLimitCacheLock.RLock()
	defer rateLimitCacheLock.RUnlock()
	pair := limitByChannelModel[fmt.Sprintf("%d\x00%s", channelId, modelName)]
	return pair[0], pair[1]
}

// ── 管理面 CRUD ──────────────────────────────────────────────

func ListRateLimits(scope string) ([]RateLimit, error) {
	q := DB.Order("id asc")
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	var rows []RateLimit
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func SaveRateLimit(in RateLimit) (RateLimit, error) {
	switch in.Scope {
	case RateLimitScopeModelGroup, RateLimitScopeChannelModel, RateLimitScopeUser, RateLimitScopeUserModelGroup:
	default:
		return in, fmt.Errorf("未知的限速维度: %q", in.Scope)
	}
	in.ModelName = strings.TrimSpace(in.ModelName)
	if in.Rpm < 0 || in.Qps < 0 {
		return in, fmt.Errorf("RPM/QPS 不能为负数")
	}
	if in.Id <= 0 {
		if err := DB.Create(&in).Error; err != nil {
			return in, err
		}
	} else {
		var cur RateLimit
		if err := DB.First(&cur, in.Id).Error; err != nil {
			return in, err
		}
		cur.Scope, cur.ModelGroupId, cur.ChannelId, cur.ModelName = in.Scope, in.ModelGroupId, in.ChannelId, in.ModelName
		cur.UserId, cur.Rpm, cur.Qps, cur.Enabled = in.UserId, in.Rpm, in.Qps, in.Enabled
		if err := DB.Save(&cur).Error; err != nil {
			return cur, err
		}
		in = cur
	}
	if err := RefreshRateLimitCache(); err != nil {
		return in, err
	}
	return in, nil
}

func DeleteRateLimit(id int) error {
	if err := DB.Delete(&RateLimit{}, id).Error; err != nil {
		return err
	}
	return RefreshRateLimitCache()
}

// BackfillRateLimitsFromLegacy 把现有的"分组限速"（设置页那张按组配的表）搬进模型组维度。
// 只在表里还没有 model_group 行时做一次 —— 之后以界面上的编辑为准，不覆盖。
func BackfillRateLimitsFromLegacy(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&RateLimit{}) {
		return nil
	}
	setting.ModelRequestRateLimitMutex.RLock()
	legacy := make(map[string][2]int, len(setting.ModelRequestRateLimitGroup))
	for name, pair := range setting.ModelRequestRateLimitGroup {
		legacy[name] = pair
	}
	setting.ModelRequestRateLimitMutex.RUnlock()
	if !setting.ModelRequestRateLimitEnabled || len(legacy) == 0 {
		return nil
	}
	var existing int64
	if err := db.Model(&RateLimit{}).Where("scope = ?", RateLimitScopeModelGroup).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	ids, err := modelGroupIdsByName(db)
	if err != nil {
		return err
	}
	migrated := 0
	for name, pair := range legacy {
		gid, ok := ids[name]
		if !ok {
			continue
		}
		row := RateLimit{Scope: RateLimitScopeModelGroup, ModelGroupId: gid, Rpm: pair[0], Qps: 0, Enabled: true}
		if err := db.Create(&row).Error; err != nil {
			common.SysLog(fmt.Sprintf("[rate-limit] 迁移分组限速 %q 失败: %v", name, err))
			continue
		}
		migrated++
	}
	if migrated > 0 {
		common.SysLog(fmt.Sprintf("[rate-limit] 现有分组限速已并入模型组：%d 条", migrated))
	}
	return nil
}

// EffectiveQpsForTest 仅供测试断言使用（取该用户在该组的 QPS 上限）。
func EffectiveQpsForTest(userId int, modelGroupName string) int {
	_, qps := EffectiveUserRateLimit(userId, modelGroupName)
	return qps
}
