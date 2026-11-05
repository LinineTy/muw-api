package model

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Ability struct {
	Group     string  `json:"group" gorm:"type:varchar(64);primaryKey;autoIncrement:false"`
	Model     string  `json:"model" gorm:"type:varchar(255);primaryKey;autoIncrement:false"`
	ChannelId int     `json:"channel_id" gorm:"primaryKey;autoIncrement:false;index"`
	Enabled   bool    `json:"enabled"`
	Priority  *int64  `json:"priority" gorm:"bigint;default:0;index"`
	Weight    uint    `json:"weight" gorm:"default:0;index"`
	Tag       *string `json:"tag" gorm:"index"`
}

type AbilityWithChannel struct {
	Ability
	ChannelType int `json:"channel_type"`
}

// ServableAbilityKeys 返回"现在真的能被路由到"的 (模型组, 模型, 渠道) 集合：
// 渠道启用 + 模型组启用 + 该渠道在分配表里为这个组勾着 + 挂载没被关。
//
// abilities 只是声明层的物化视图，渠道停用、组里取消勾选、关掉挂载之后它会滞后
// （渠道保存又会按声明重新点亮），所以给用户看的清单（模型广场、模型列表）一律再过这一层。
// 返回 nil 表示环境不完整（老库/单测只建了 abilities）——调用方按不过滤处理。
func ServableAbilityKeys() map[string]bool {
	if DB == nil || !DB.Migrator().HasTable(&ChannelModelAssignment{}) ||
		!DB.Migrator().HasTable(&ModelGroup{}) || !DB.Migrator().HasTable(&ModelGroupModel{}) {
		return nil
	}
	// 分配表还是空的（新装/回填未完成）⇒ 不作过滤，避免把整站模型列表清空。
	var total int64
	if err := DB.Model(&ChannelModelAssignment{}).Count(&total).Error; err != nil || total == 0 {
		return nil
	}
	var rows []struct {
		Group     string
		ModelName string
		ChannelId int
	}
	err := DB.Table("channel_model_assignments AS cma").
		Select("mg.name AS `group`, cma.model_name AS model_name, cma.channel_id AS channel_id").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Joins("JOIN channels c ON c.id = cma.channel_id").
		Joins("LEFT JOIN model_group_models mgm ON mgm.model_group_id = mg.id AND mgm.model_name = cma.model_name").
		Where("cma.enabled = ? AND mg.enabled = ? AND c.status = ? AND (mgm.id IS NULL OR mgm.enabled = ?)",
			true, true, common.ChannelStatusEnabled, true).
		Scan(&rows).Error
	if err != nil {
		common.SysLog(common.LogText("load servable abilities failed: %v", err))
		return nil
	}
	keys := make(map[string]bool, len(rows))
	for _, r := range rows {
		keys[r.Group+"\x00"+r.ModelName+"\x00"+strconv.Itoa(r.ChannelId)] = true
	}
	return keys
}

func servableKey(group, modelName string, channelId int) string {
	return group + "\x00" + modelName + "\x00" + strconv.Itoa(channelId)
}

func GetAllEnableAbilityWithChannels() ([]AbilityWithChannel, error) {
	var abilities []AbilityWithChannel
	err := DB.Table("abilities").
		Select("abilities.*, channels.type as channel_type").
		Joins("left join channels on abilities.channel_id = channels.id").
		Where("abilities.enabled = ?", true).
		Scan(&abilities).Error
	if err != nil {
		return nil, err
	}
	if keys := ServableAbilityKeys(); keys != nil {
		kept := abilities[:0]
		for _, a := range abilities {
			if keys[servableKey(a.Group, a.Model, a.ChannelId)] {
				kept = append(kept, a)
			}
		}
		abilities = kept
	}
	return abilities, nil
}

func GetGroupEnabledModels(group string) []string {
	var rows []struct {
		Group     string
		ModelName string
		ChannelId int
	}
	if err := DB.Table("abilities").Select("`group`, model AS model_name, channel_id").
		Where("`group` = ? and enabled = ?", group, true).Scan(&rows).Error; err != nil {
		return nil
	}
	keys := ServableAbilityKeys()
	seen := map[string]bool{}
	models := make([]string, 0, len(rows))
	for _, r := range rows {
		if keys != nil && !keys[servableKey(r.Group, r.ModelName, r.ChannelId)] {
			continue
		}
		if !seen[r.ModelName] {
			seen[r.ModelName] = true
			models = append(models, r.ModelName)
		}
	}
	return models
}

// GetDeclaredModels 返回所有渠道声明过的模型名（不看渠道当前是否启用）。
// 自动禁用规则需要能写到只存在于停用渠道上的模型：渠道一停，GetEnabledModels
// 里就没有它了，规则编辑器会连名字都选不出来。
func GetDeclaredModels() []string {
	var rows []struct {
		ModelName string
	}
	if err := DB.Table("abilities").Select("model AS model_name").Scan(&rows).Error; err != nil {
		return nil
	}
	seen := map[string]bool{}
	models := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.ModelName == "" || seen[r.ModelName] {
			continue
		}
		seen[r.ModelName] = true
		models = append(models, r.ModelName)
	}
	sort.Strings(models)
	return models
}

func GetEnabledModels() []string {
	var rows []struct {
		Group     string
		ModelName string
		ChannelId int
	}
	if err := DB.Table("abilities").Select("`group`, model AS model_name, channel_id").
		Where("enabled = ?", true).Scan(&rows).Error; err != nil {
		return nil
	}
	keys := ServableAbilityKeys()
	seen := map[string]bool{}
	models := make([]string, 0, len(rows))
	for _, r := range rows {
		if keys != nil && !keys[servableKey(r.Group, r.ModelName, r.ChannelId)] {
			continue
		}
		if !seen[r.ModelName] {
			seen[r.ModelName] = true
			models = append(models, r.ModelName)
		}
	}
	return models
}

func GetAllEnableAbilities() []Ability {
	var abilities []Ability
	DB.Find(&abilities, "enabled = ?", true)
	return abilities
}

func getPriority(group string, model string, retry int) (int, error) {

	var priorities []int
	err := DB.Model(&Ability{}).
		Select("DISTINCT(priority)").
		Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true).
		Order("priority DESC").              // 按优先级降序排序
		Pluck("priority", &priorities).Error // Pluck用于将查询的结果直接扫描到一个切片中

	if err != nil {
		// 处理错误
		return 0, err
	}

	if len(priorities) == 0 {
		// 如果没有查询到优先级，则返回错误
		return 0, errors.New("database consistency is broken")
	}

	// 确定要使用的优先级
	var priorityToUse int
	if retry >= len(priorities) {
		// 如果重试次数大于优先级数，则使用最小的优先级
		priorityToUse = priorities[len(priorities)-1]
	} else {
		priorityToUse = priorities[retry]
	}
	return priorityToUse, nil
}

func getChannelQuery(group string, model string, retry int) (*gorm.DB, error) {
	maxPrioritySubQuery := DB.Model(&Ability{}).Select("MAX(priority)").Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true)
	channelQuery := DB.Where(commonGroupCol+" = ? and model = ? and enabled = ? and priority = (?)", group, model, true, maxPrioritySubQuery)
	if retry != 0 {
		priority, err := getPriority(group, model, retry)
		if err != nil {
			return nil, err
		} else {
			channelQuery = DB.Where(commonGroupCol+" = ? and model = ? and enabled = ? and priority = ?", group, model, true, priority)
		}
	}

	return channelQuery, nil
}

func GetChannel(
	group string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
) (*Channel, error) {
	var abilities []Ability
	err := DB.Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true).Order("priority DESC, weight DESC").Find(&abilities).Error
	if err != nil {
		return nil, err
	}
	abilities = filterAbilitiesByConstraints(abilities, model, filters)
	// Like the memory cache, retry with the routing name (for example without
	// @ modifiers) when no channel serves the exact name.
	if normalized := ratio_setting.RoutingMatchModelName(model); len(abilities) == 0 && normalized != "" && normalized != model {
		err = DB.Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, normalized, true).Order("priority DESC, weight DESC").Find(&abilities).Error
		if err != nil {
			return nil, err
		}
		abilities = filterAbilitiesByConstraints(abilities, model, filters)
	}
	if len(abilities) > 0 {
		priorities := make([]int64, 0)
		seen := make(map[int64]bool)
		for _, ability := range abilities {
			priority := int64(0)
			if ability.Priority != nil {
				priority = *ability.Priority
			}
			if !seen[priority] {
				seen[priority] = true
				priorities = append(priorities, priority)
			}
		}
		sort.Slice(priorities, func(i, j int) bool { return priorities[i] > priorities[j] })
		if retry >= len(priorities) {
			retry = len(priorities) - 1
		}
		targetPriority := priorities[retry]
		abilities = lo.Filter(abilities, func(ability Ability, _ int) bool {
			return ability.Priority == nil && targetPriority == 0 || ability.Priority != nil && *ability.Priority == targetPriority
		})
		// 与内存缓存路径一致：冷却只在同一优先级档内摘，档位结构与重试序号都不变。
		abilities = skipCoolingDownAbilities(abilities)
	}
	channel := Channel{}
	if len(abilities) > 0 {
		// Randomly choose one
		weightSum := uint(0)
		for _, ability_ := range abilities {
			weightSum += ability_.Weight + 10
		}
		// Randomly choose one
		weight := common.GetRandomInt(int(weightSum))
		for _, ability_ := range abilities {
			weight -= int(ability_.Weight) + 10
			//log.Printf("weight: %d, ability weight: %d", weight, *ability_.Weight)
			if weight <= 0 {
				channel.Id = ability_.ChannelId
				break
			}
		}
	} else {
		return nil, nil
	}
	err = DB.First(&channel, "id = ?", channel.Id).Error
	if err != nil {
		return nil, err
	}
	// 挂载渠道内模型设置（禁用/上下文覆盖），供渠道级 context 校验使用；
	// 加载失败不阻断选路（禁用态已由 abilities.enabled 过滤）。
	_ = channel.loadModelSettings(nil)
	// 挂载账户（凭证真相源：转发取 key/多key轮询/代理都走账户）。
	_ = channel.loadAccount()
	return &channel, nil
}

// filterAbilitiesByConstraints applies the same ChannelSatisfiesFilters
// predicate used by the memory-cache path. A failed channel lookup fails
// closed when a task-plugin identity is required and fails open otherwise.
func filterAbilitiesByConstraints(abilities []Ability, modelName string, filters []dto.ChannelFilter) []Ability {
	if len(abilities) == 0 {
		return nil
	}

	channelIds := make([]int, 0, len(abilities))
	seen := make(map[int]struct{}, len(abilities))
	for _, ability := range abilities {
		if _, ok := seen[ability.ChannelId]; ok {
			continue
		}
		seen[ability.ChannelId] = struct{}{}
		channelIds = append(channelIds, ability.ChannelId)
	}

	var channels []*Channel
	if err := DB.Where("id IN ?", channelIds).Find(&channels).Error; err != nil {
		if identityFilterRequiresKey(filters) {
			return nil
		}
		return abilities
	}

	channelsByID := make(map[int]*Channel, len(channels))
	for _, channel := range channels {
		channelsByID[channel.Id] = channel
	}

	filtered := make([]Ability, 0, len(abilities))
	for _, ability := range abilities {
		channel := channelsByID[ability.ChannelId]
		if ok, _ := ChannelSatisfiesFilters(channel, modelName, filters); ok {
			filtered = append(filtered, ability)
		}
	}
	return filtered
}

func identityFilterRequiresKey(filters []dto.ChannelFilter) bool {
	for _, filter := range filters {
		if filter.Kind == dto.FilterTaskPluginIdentity && filter.TaskPluginKey != "" {
			return true
		}
	}
	return false
}

func (channel *Channel) AddAbilities(tx *gorm.DB) error {
	if err := channel.ensureDisabledModelsLoaded(tx); err != nil {
		return err
	}
	models_ := strings.Split(channel.Models, ",")
	groups_ := strings.Split(channel.Group, ",")
	abilitySet := make(map[string]struct{})
	abilities := make([]Ability, 0, len(models_))
	for _, model := range models_ {
		for _, group := range groups_ {
			key := group + "|" + model
			if _, exists := abilitySet[key]; exists {
				continue
			}
			abilitySet[key] = struct{}{}
			ability := Ability{
				Group:     group,
				Model:     model,
				ChannelId: channel.Id,
				Enabled:   channel.Status == common.ChannelStatusEnabled && !channel.DisabledModels[model],
				Priority:  channel.Priority,
				Weight:    uint(channel.GetWeight()),
				Tag:       channel.Tag,
			}
			abilities = append(abilities, ability)
		}
	}
	if len(abilities) == 0 {
		return nil
	}
	// choose DB or provided tx
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	for _, chunk := range lo.Chunk(abilities, 50) {
		err := useDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&chunk).Error
		if err != nil {
			return err
		}
	}
	// 分配表跟着走：渠道保存只补缺/删多，不覆盖手工关掉的那条。
	if err := SyncAssignmentsForChannel(tx, channel); err != nil {
		return err
	}
	return nil
}

func (channel *Channel) DeleteAbilities() error {
	if err := DB.Where("channel_id = ?", channel.Id).Delete(&Ability{}).Error; err != nil {
		return err
	}
	return DeleteAssignmentsForChannel(DB, channel.Id)
}

// UpdateAbilities updates abilities of this channel.
// Make sure the channel is completed before calling this function.
func (channel *Channel) UpdateAbilities(tx *gorm.DB) error {
	isNewTx := false
	// 如果没有传入事务，创建新的事务
	if tx == nil {
		tx = DB.Begin()
		if tx.Error != nil {
			return tx.Error
		}
		isNewTx = true
		defer func() {
			if r := recover(); r != nil {
				tx.Rollback()
			}
		}()
	}

	// First delete all abilities of this channel
	err := tx.Where("channel_id = ?", channel.Id).Delete(&Ability{}).Error
	if err != nil {
		if isNewTx {
			tx.Rollback()
		}
		return err
	}

	// Then add new abilities
	if err := channel.ensureDisabledModelsLoaded(tx); err != nil {
		if isNewTx {
			tx.Rollback()
		}
		return err
	}
	models_ := channel.GetModels()
	groups_ := strings.Split(channel.Group, ",")
	abilitySet := make(map[string]struct{})
	abilities := make([]Ability, 0, len(models_))
	for _, model := range models_ {
		for _, group := range groups_ {
			key := group + "|" + model
			if _, exists := abilitySet[key]; exists {
				continue
			}
			abilitySet[key] = struct{}{}
			ability := Ability{
				Group:     group,
				Model:     model,
				ChannelId: channel.Id,
				Enabled:   channel.Status == common.ChannelStatusEnabled && !channel.DisabledModels[model],
				Priority:  channel.Priority,
				Weight:    uint(channel.GetWeight()),
				Tag:       channel.Tag,
			}
			abilities = append(abilities, ability)
		}
	}

	if len(abilities) > 0 {
		for _, chunk := range lo.Chunk(abilities, 50) {
			err = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&chunk).Error
			if err != nil {
				if isNewTx {
					tx.Rollback()
				}
				return err
			}
		}
	}

	// 分配表跟着走（提交前，保证同一事务里一致）
	if err := SyncAssignmentsForChannel(tx, channel); err != nil {
		if isNewTx {
			tx.Rollback()
		}
		return err
	}

	// 如果是新创建的事务，需要提交
	if isNewTx {
		return tx.Commit().Error
	}

	return nil
}

func UpdateAbilityStatus(channelId int, status bool) error {
	err := DB.Model(&Ability{}).Where("channel_id = ?", channelId).Select("enabled").Update("enabled", status).Error
	if err != nil {
		return err
	}
	// 渠道整体启用会把渠道内被单独禁用的模型也置为 enabled，恢复禁用态；
	// 整体禁用（status=false）时全部为 false，无需恢复。
	if status {
		return ReapplyDisabledModels([]int{channelId})
	}
	return nil
}

func UpdateAbilityStatusByTag(tag string, status bool) error {
	err := DB.Model(&Ability{}).Where("tag = ?", tag).Select("enabled").Update("enabled", status).Error
	if err != nil {
		return err
	}
	if !status {
		return nil
	}
	var channelIds []int
	if err := DB.Model(&Channel{}).Where("tag = ?", tag).Pluck("id", &channelIds).Error; err != nil {
		return err
	}
	return ReapplyDisabledModels(channelIds)
}

// ReapplyDisabledModels 把渠道内被单独禁用的模型重新置为 disabled
// （abilities.enabled=false）。供 UpdateAbilityStatus/UpdateAbilityStatusByTag 整渠道/
// 整 tag 置 enabled 后调用，恢复渠道内模型级禁用态。
// 用 GORM 通用查询+逐条更新，避免 SQLite/MySQL/PG 的 UPDATE JOIN 方言差异。
func ReapplyDisabledModels(channelIds []int) error {
	if len(channelIds) == 0 {
		return nil
	}
	var disabled []ChannelModelSetting
	if err := DB.Where("channel_id IN (?) AND enabled = ?", channelIds, false).
		Find(&disabled).Error; err != nil {
		return err
	}
	for _, s := range disabled {
		if err := DB.Model(&Ability{}).
			Where("channel_id = ? AND model = ?", s.ChannelId, s.Model).
			Update("enabled", false).Error; err != nil {
			return err
		}
	}
	return nil
}

func UpdateAbilityByTag(tag string, newTag *string, priority *int64, weight *uint) error {
	ability := Ability{}
	if newTag != nil {
		ability.Tag = newTag
	}
	if priority != nil {
		ability.Priority = priority
	}
	if weight != nil {
		ability.Weight = *weight
	}
	return DB.Model(&Ability{}).Where("tag = ?", tag).Updates(ability).Error
}

var fixLock = sync.Mutex{}

func FixAbility() (int, int, error) {
	lock := fixLock.TryLock()
	if !lock {
		return 0, 0, common.NewMessage("A repair task is already running. Please try again later")
	}
	defer fixLock.Unlock()

	// truncate abilities table
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		err := DB.Exec("DELETE FROM abilities").Error
		if err != nil {
			common.SysLog(common.LogText("Delete abilities failed: %s", err.Error()))
			return 0, 0, err
		}
	} else {
		err := DB.Exec("TRUNCATE TABLE abilities").Error
		if err != nil {
			common.SysLog(common.LogText("Truncate abilities failed: %s", err.Error()))
			return 0, 0, err
		}
	}
	var channels []*Channel
	// Find all channels
	err := DB.Model(&Channel{}).Find(&channels).Error
	if err != nil {
		return 0, 0, err
	}
	if len(channels) == 0 {
		return 0, 0, nil
	}
	successCount := 0
	failCount := 0
	for _, chunk := range lo.Chunk(channels, 50) {
		ids := lo.Map(chunk, func(c *Channel, _ int) int { return c.Id })
		// Delete all abilities of this channel
		err = DB.Where("channel_id IN ?", ids).Delete(&Ability{}).Error
		if err != nil {
			common.SysLog(common.LogText("Delete abilities failed: %s", err.Error()))
			failCount += len(chunk)
			continue
		}
		// Then add new abilities
		for _, channel := range chunk {
			err = channel.AddAbilities(nil)
			if err != nil {
				common.SysLog(common.LogText("Add abilities for channel %d failed: %s", channel.Id, err.Error()))
				failCount++
			} else {
				successCount++
			}
		}
	}
	InitChannelCache()
	return successCount, failCount, nil
}
