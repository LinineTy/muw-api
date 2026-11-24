package model

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	NameRuleExact = iota
	NameRulePrefix
	NameRuleContains
	NameRuleSuffix
)

type ModelSquareState string

const (
	ModelSquareVisible     ModelSquareState = "visible"
	ModelSquareUnavailable ModelSquareState = "unavailable"
	ModelSquareHidden      ModelSquareState = "hidden"
	ModelSquarePartial     ModelSquareState = "partial"
)

type BoundChannel struct {
	ChannelId int    `json:"channel_id"`
	Name      string `json:"name"`
	Type      int    `json:"type"`
}

type Model struct {
	Id                 int            `json:"id"`
	ModelName          string         `json:"model_name" gorm:"size:128;not null;uniqueIndex:uk_model_name_delete_at,priority:1"`
	Description        string         `json:"description,omitempty" gorm:"type:text"`
	Icon               string         `json:"icon,omitempty" gorm:"type:varchar(128)"`
	Tags               string         `json:"tags,omitempty" gorm:"type:varchar(255)"`
	VendorID           int            `json:"vendor_id,omitempty" gorm:"index"`
	Endpoints          string         `json:"endpoints,omitempty" gorm:"type:text"`
	SupportedEndpoints []string       `json:"supported_endpoints,omitempty" gorm:"-"`
	Status             int            `json:"status" gorm:"default:1"`
	SyncOfficial       int            `json:"sync_official" gorm:"default:1"`
	CreatedTime        int64          `json:"created_time" gorm:"bigint"`
	UpdatedTime        int64          `json:"updated_time" gorm:"bigint"`
	DeletedAt          gorm.DeletedAt `json:"-" gorm:"index;uniqueIndex:uk_model_name_delete_at,priority:2"`

	BoundChannels []BoundChannel `json:"bound_channels,omitempty" gorm:"-"`
	EnableGroups  []string       `json:"enable_groups,omitempty" gorm:"-"`
	QuotaTypes    []int          `json:"quota_types,omitempty" gorm:"-"`
	NameRule      int            `json:"name_rule" gorm:"default:0"`

	// ContextWindow 该模型的最大上下文窗口（token）。0/空 = 不限制。
	// relay 转发时估算输入 prompt tokens 超限则 400 拒绝（输出预算不参与判定，
	// 见 service/context_window.go）。渠道内可按模型覆盖（channel_model_settings）。
	ContextWindow *int `json:"context_window,omitempty"`

	MatchedModels []string `json:"matched_models,omitempty" gorm:"-"`
	MatchedCount  int      `json:"matched_count,omitempty" gorm:"-"`

	HasMetadata            bool               `json:"has_metadata" gorm:"-"`
	ConfiguredChannelCount int                `json:"configured_channel_count" gorm:"-"`
	SquareState            ModelSquareState   `json:"square_state" gorm:"-"`
	Availability           *ModelAvailability `json:"availability,omitempty" gorm:"-"`
}

// ModelAvailability 一个模型"能不能展示/能不能用"的逐项体检结果。
// 判据与选路/广场一致：元数据启用 → 渠道声明 → 渠道启用 → 组内挂载 → 组内勾选 → 账户可用。
type ModelAvailability struct {
	MetadataEnabled  bool     `json:"metadata_enabled"`
	DeclaredChannels int      `json:"declared_channels"`
	EnabledChannels  int      `json:"enabled_channels"`
	MountedGroups    []string `json:"mounted_groups"`
	AssignedChannels int      `json:"assigned_channels"`
	BoundAccounts    int      `json:"bound_accounts"`
	UsableAccounts   int      `json:"usable_accounts"`
	// Blocking 缺的环节，按顺序：metadata_disabled / no_channel / no_enabled_channel /
	// not_mounted / no_assignment / no_account。空数组 = 可以正常展示。
	Blocking     []string `json:"blocking"`
	MatchedTotal int      `json:"matched_total"`
	MatchedReady int      `json:"matched_ready"`
}

// MatchesName applies a metadata rule to a concrete channel model name.
func (mi *Model) MatchesName(name string) bool {
	switch mi.NameRule {
	case NameRulePrefix:
		return strings.HasPrefix(name, mi.ModelName)
	case NameRuleSuffix:
		return strings.HasSuffix(name, mi.ModelName)
	case NameRuleContains:
		return strings.Contains(name, mi.ModelName)
	default:
		return name == mi.ModelName
	}
}

// resolveModelMetadata preserves catalog precedence: exact, prefix, suffix,
// then contains. The first matching record within a rule type wins.
func resolveModelMetadata(records []Model, names []string) map[string]*Model {
	resolved := make(map[string]*Model)
	for i := range records {
		if records[i].NameRule == NameRuleExact {
			resolved[records[i].ModelName] = &records[i]
		}
	}
	for _, rule := range []int{NameRulePrefix, NameRuleSuffix, NameRuleContains} {
		for i := range records {
			metadata := &records[i]
			if metadata.NameRule != rule {
				continue
			}
			for _, name := range names {
				if _, exists := resolved[name]; !exists && metadata.MatchesName(name) {
					resolved[name] = metadata
				}
			}
		}
	}
	return resolved
}

// ResolveModelMetadataForNames returns the metadata row that applies to each
// concrete model name, including rows whose catalog entry is disabled or has no
// enabled channel. Exact rules win, then prefix, suffix and contains; names
// without a match are omitted.
func ResolveModelMetadataForNames(names []string) (map[string]*Model, error) {
	var records []Model
	if err := DB.Find(&records).Error; err != nil {
		return nil, err
	}
	return resolveModelMetadata(records, names), nil
}

// normalizeAvailability 保证 JSON 里是 [] 而不是 null（前端会直接 .length/.join）。
func normalizeAvailability(av *ModelAvailability) {
	if av.MountedGroups == nil {
		av.MountedGroups = []string{}
	}
	if av.Blocking == nil {
		av.Blocking = []string{}
	}
}

// buildModelAvailability 对一个具体模型名做逐项体检（不含元数据启用，那一项按行判）。
// 判据与选路一致：渠道启用 + 组启用 + 挂载开 + 组内勾选。
func buildModelAvailability(configured map[string][]int) map[string]*ModelAvailability {
	// 模型组三张表不存在或分配还没回填（老库/新装）⇒ 本项体检不适用，调用方回退旧口径。
	if DB == nil || !DB.Migrator().HasTable(&ModelGroup{}) || !DB.Migrator().HasTable(&ModelGroupModel{}) ||
		!DB.Migrator().HasTable(&ChannelModelAssignment{}) {
		return nil
	}
	var total int64
	if err := DB.Model(&ChannelModelAssignment{}).Count(&total).Error; err != nil || total == 0 {
		return nil
	}
	channelStatus := map[int]int{}
	var channels []Channel
	if err := DB.Select("id", "status").Find(&channels).Error; err != nil {
		return nil
	}
	for _, c := range channels {
		channelStatus[c.Id] = c.Status
	}
	groupName := map[int]string{}
	groupEnabled := map[int]bool{}
	var groups []ModelGroup
	if err := DB.Select("id", "name", "enabled").Find(&groups).Error; err != nil {
		return nil
	}
	for _, g := range groups {
		groupName[g.Id] = g.Name
		groupEnabled[g.Id] = g.Enabled
	}
	mountsByModel := map[string][]ModelGroupModel{}
	var mounts []ModelGroupModel
	if err := DB.Select("model_group_id", "model_name", "enabled").Find(&mounts).Error; err != nil {
		return nil
	}
	for _, m := range mounts {
		mountsByModel[m.ModelName] = append(mountsByModel[m.ModelName], m)
	}
	assigns := map[string][]int{} // gid|model -> 勾着的渠道
	var rows []ChannelModelAssignment
	if err := DB.Select("model_group_id", "model_name", "channel_id", "enabled").Find(&rows).Error; err != nil {
		return nil
	}
	for _, r := range rows {
		if !r.Enabled {
			continue
		}
		k := strconv.Itoa(r.ModelGroupId) + "|" + r.ModelName
		assigns[k] = append(assigns[k], r.ChannelId)
	}
	accountsByChannel := map[int][]int{}
	var binds []struct {
		ChannelId int
		Status    int
	}
	if err := DB.Table("channel_accounts ca").
		Select("ca.channel_id AS channel_id, a.status AS status").
		Joins("JOIN accounts a ON a.id = ca.account_id").
		Scan(&binds).Error; err == nil {
		for _, b := range binds {
			accountsByChannel[b.ChannelId] = append(accountsByChannel[b.ChannelId], b.Status)
		}
	}

	out := make(map[string]*ModelAvailability, len(configured))
	for name, ids := range configured {
		av := &ModelAvailability{MatchedTotal: 1}
		seen := map[int]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			av.DeclaredChannels++
			if channelStatus[id] == common.ChannelStatusEnabled {
				av.EnabledChannels++
			}
		}
		mountedSet := map[string]bool{}
		assignedSet := map[int]bool{}
		for _, m := range mountsByModel[name] {
			if !m.Enabled || !groupEnabled[m.ModelGroupId] {
				continue
			}
			mountedSet[groupName[m.ModelGroupId]] = true
			for _, ch := range assigns[strconv.Itoa(m.ModelGroupId)+"|"+name] {
				if channelStatus[ch] == common.ChannelStatusEnabled {
					assignedSet[ch] = true
				}
			}
		}
		for g := range mountedSet {
			av.MountedGroups = append(av.MountedGroups, g)
		}
		sort.Strings(av.MountedGroups)
		av.AssignedChannels = len(assignedSet)
		for ch := range assignedSet {
			for _, st := range accountsByChannel[ch] {
				av.BoundAccounts++
				if st == common.ChannelStatusEnabled {
					av.UsableAccounts++
				}
			}
		}
		if av.DeclaredChannels == 0 {
			av.Blocking = append(av.Blocking, "no_channel")
		} else if av.EnabledChannels == 0 {
			av.Blocking = append(av.Blocking, "no_enabled_channel")
		}
		if len(av.MountedGroups) == 0 {
			av.Blocking = append(av.Blocking, "not_mounted")
		} else if av.AssignedChannels == 0 {
			av.Blocking = append(av.Blocking, "no_assignment")
		}
		if av.AssignedChannels > 0 && av.BoundAccounts > 0 && av.UsableAccounts == 0 {
			av.Blocking = append(av.Blocking, "no_account")
		}
		av.MatchedReady = 0
		if len(av.Blocking) == 0 {
			av.MatchedReady = 1
		}
		out[name] = av
	}
	return out
}

// FillModelSquareStates applies the same metadata policy as the public catalog
// to live routes, then aggregates concrete models for metadata rule rows.
func FillModelSquareStates(rows []*Model, configured map[string][]int, connections []ModelConnection) error {
	var metadata []Model
	if err := DB.Find(&metadata).Error; err != nil {
		return err
	}
	nameSet := make(map[string]struct{}, len(configured))
	for name := range configured {
		nameSet[name] = struct{}{}
	}
	for _, row := range rows {
		if row != nil && row.NameRule == NameRuleExact {
			nameSet[row.ModelName] = struct{}{}
		}
	}
	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}
	resolved := resolveModelMetadata(metadata, names)
	// "可用"不再只看 abilities（渠道声明）：挂载关掉/组内没勾选同样不可用。
	// 一个渠道都没有的模型也要有体检结果（缺的就是 no_channel），所以按 names 建输入。
	availabilityInput := make(map[string][]int, len(names))
	for _, name := range names {
		availabilityInput[name] = configured[name]
	}
	availability := buildModelAvailability(availabilityInput)
	available := make(map[string]bool, len(availability))
	if availability != nil {
		for name, av := range availability {
			if len(av.Blocking) == 0 {
				available[name] = true
			}
		}
	} else {
		// 没有模型组数据可判（老库/新装）：回退旧口径（有启用的渠道声明即算可见）。
		for _, connection := range connections {
			available[connection.Model] = true
		}
	}
	states := make(map[string]ModelSquareState, len(names))
	for _, name := range names {
		state := ModelSquareUnavailable
		if policy := resolved[name]; policy != nil && policy.Status != 1 {
			state = ModelSquareHidden
		} else if available[name] {
			state = ModelSquareVisible
		}
		states[name] = state
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		if row.NameRule == NameRuleExact {
			row.SquareState = states[row.ModelName]
			if av := availability[row.ModelName]; av != nil {
				copied := *av
				normalizeAvailability(&copied)
				copied.MetadataEnabled = row.Status == 1
				if row.Status != 1 {
					copied.Blocking = append([]string{"metadata_disabled"}, copied.Blocking...)
					copied.MatchedReady = 0
				}
				row.Availability = &copied
			}
			continue
		}
		total, visible, hidden := 0, 0, 0
		for name := range configured {
			if !row.MatchesName(name) {
				continue
			}
			total++
			switch states[name] {
			case ModelSquareVisible:
				visible++
			case ModelSquareHidden:
				hidden++
			}
		}
		agg := &ModelAvailability{MatchedTotal: total}
		blockers := map[string]bool{}
		seenGroup := map[string]bool{}
		for name := range configured {
			if !row.MatchesName(name) {
				continue
			}
			av := availability[name]
			if av == nil {
				continue
			}
			agg.DeclaredChannels += av.DeclaredChannels
			agg.EnabledChannels += av.EnabledChannels
			agg.AssignedChannels += av.AssignedChannels
			agg.BoundAccounts += av.BoundAccounts
			agg.UsableAccounts += av.UsableAccounts
			if len(av.Blocking) == 0 {
				agg.MatchedReady++
			} else {
				for _, b := range av.Blocking {
					blockers[b] = true
				}
			}
			for _, g := range av.MountedGroups {
				if !seenGroup[g] {
					seenGroup[g] = true
					agg.MountedGroups = append(agg.MountedGroups, g)
				}
			}
		}
		sort.Strings(agg.MountedGroups)
		agg.MetadataEnabled = row.Status == 1
		if row.Status != 1 {
			blockers["metadata_disabled"] = true
			agg.MatchedReady = 0
		}
		if agg.MatchedReady > 0 {
			blockers = map[string]bool{} // 只要有一个具体模型能展示，就不算"缺条件"
		}
		for _, k := range []string{"metadata_disabled", "no_channel", "no_enabled_channel", "not_mounted", "no_assignment", "no_account"} {
			if blockers[k] {
				agg.Blocking = append(agg.Blocking, k)
			}
		}
		normalizeAvailability(agg)
		row.Availability = agg
		row.SquareState = ModelSquareUnavailable
		switch {
		case total == 0:
			if row.Status != 1 {
				row.SquareState = ModelSquareHidden
			}
		case hidden == total:
			row.SquareState = ModelSquareHidden
		case visible == total:
			row.SquareState = ModelSquareVisible
		case visible > 0:
			row.SquareState = ModelSquarePartial
		}
	}
	return nil
}

// GetConfiguredModelChannels includes disabled channels and reads no credentials.
func GetConfiguredModelChannels() (map[string][]int, error) {
	var channels []Channel
	if err := DB.Select("id", "models").Find(&channels).Error; err != nil {
		return nil, err
	}
	configured := make(map[string][]int)
	for _, channel := range channels {
		for _, name := range normalizeLookupValues(channel.GetModels()) {
			configured[name] = append(configured[name], channel.Id)
		}
	}
	return configured, nil
}

// SearchModelsWithChannels augments metadata with concrete configured names.
// Synthetic rows never persist and never affect the public pricing catalog.
func SearchModelsWithChannels(keyword, vendor, status, syncOfficial string, offset, limit int) ([]*Model, int64, error) {
	records, _, err := SearchModels(keyword, vendor, status, syncOfficial, 0, -1)
	if err != nil {
		return nil, 0, err
	}
	_, filterStatus := parseModelStatusFilter(status)
	_, filterSync := parseModelSyncFilter(syncOfficial)
	if !filterStatus && !filterSync && (vendor == "" || vendor == "0") {
		configured, err := GetConfiguredModelChannels()
		if err != nil {
			return nil, 0, err
		}
		var exactNames []string
		if err := DB.Model(&Model{}).Where("name_rule = ?", NameRuleExact).Pluck("model_name", &exactNames).Error; err != nil {
			return nil, 0, err
		}
		for _, name := range exactNames {
			delete(configured, name)
		}
		names := make([]string, 0, len(configured))
		for name := range configured {
			if keyword == "" || strings.Contains(strings.ToLower(name), strings.ToLower(keyword)) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			records = append(records, &Model{ModelName: name, NameRule: NameRuleExact})
		}
	}
	total := len(records)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []*Model{}, int64(total), nil
	}
	end := total
	if limit >= 0 && limit < total-offset {
		end = offset + limit
	}
	return records[offset:end], int64(total), nil
}

func (mi *Model) Insert() error {
	return metadataTransaction(func(tx *gorm.DB) error {
		if err := validateModelVendor(tx, mi.VendorID); err != nil {
			return err
		}
		now := common.GetTimestamp()
		mi.CreatedTime, mi.UpdatedTime = now, now
		status, syncOfficial := mi.Status, mi.SyncOfficial
		if err := tx.Create(mi).Error; err != nil {
			return err
		}
		mi.Status, mi.SyncOfficial = status, syncOfficial
		return tx.Model(&Model{}).Where("id = ?", mi.Id).Updates(map[string]any{"status": status, "sync_official": syncOfficial}).Error
	})
}

func IsModelNameDuplicated(id int, name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	var cnt int64
	err := DB.Model(&Model{}).Where("model_name = ? AND id <> ?", name, id).Count(&cnt).Error
	return cnt > 0, err
}

func (mi *Model) Update() error {
	return metadataTransaction(func(tx *gorm.DB) error {
		if err := validateModelVendor(tx, mi.VendorID); err != nil {
			return err
		}
		mi.UpdatedTime = common.GetTimestamp()
		// 使用 Select 强制更新所有字段，包括零值
		return tx.Model(&Model{}).Where("id = ?", mi.Id).
			Select("model_name", "description", "icon", "tags", "vendor_id", "endpoints", "status", "sync_official", "name_rule", "context_window", "updated_time").
			Updates(mi).Error
	})
}

func (mi *Model) Delete() error {
	_, err := DeleteModelMetadata([]int{mi.Id}, false, false)
	return err
}

type ModelDeleteResult struct {
	DeletedCount    int `json:"deleted_count"`
	UpdatedChannels int `json:"updated_channels"`
}

// DeleteModelMetadata optionally removes exact model names from every channel.
// Channel removal requires exact-match metadata records. Pricing removal
// clears the selected names without expanding metadata matching rules.
func DeleteModelMetadata(ids []int, removeFromChannels, removePricing bool) (ModelDeleteResult, error) {
	result := ModelDeleteResult{}
	if len(ids) == 0 || len(ids) > 1000 {
		return result, errors.New("select between 1 and 1000 models")
	}
	selected := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return result, errors.New("invalid model ID")
		}
		selected[id] = struct{}{}
	}
	modelIDs := make([]int, 0, len(selected))
	for id := range selected {
		modelIDs = append(modelIDs, id)
	}
	sort.Ints(modelIDs)
	names := make(map[string]struct{}, len(modelIDs))
	deleteRecords := func(tx *gorm.DB) error {
		var records []Model
		if err := lockForUpdate(tx).Where("id IN ?", modelIDs).Order("id").Find(&records).Error; err != nil {
			return err
		}
		if len(records) != len(modelIDs) {
			return errors.New("selected models changed; reload before deleting")
		}
		for _, record := range records {
			if removeFromChannels && record.NameRule != NameRuleExact {
				return errors.New("only exact-match models can be removed from channels")
			}
			names[record.ModelName] = struct{}{}
		}
		if removeFromChannels {
			var channels []Channel
			// Read only routing fields. Lock channels in a consistent order, then
			// update models and abilities in the same transaction as metadata.
			if err := lockForUpdate(tx).Select("id", "models", "status", "group", "priority", "weight", "tag").Order("id").Find(&channels).Error; err != nil {
				return err
			}
			for _, channel := range channels {
				models := channel.GetModels()
				remaining := make([]string, 0, len(models))
				for _, name := range models {
					if _, remove := names[strings.TrimSpace(name)]; !remove {
						remaining = append(remaining, name)
					}
				}
				if len(remaining) == len(models) {
					continue
				}
				channel.Models = strings.Join(remaining, ",")
				if err := tx.Model(&Channel{}).Where("id = ?", channel.Id).Update("models", channel.Models).Error; err != nil {
					return err
				}
				if err := channel.UpdateAbilities(tx); err != nil {
					return err
				}
				result.UpdatedChannels++
			}
		}
		if err := tx.Where("id IN ?", modelIDs).Delete(&Model{}).Error; err != nil {
			return err
		}
		result.DeletedCount = len(records)
		return nil
	}
	var err error
	if removePricing {
		// Use the pricing mutation path so both option persistence and runtime
		// publication stay serialized with ordinary pricing saves. All database
		// writes share one transaction; runtime prices publish only after commit.
		metadataMutationMu.Lock()
		defer metadataMutationMu.Unlock()
		err = mutateModelPricingOptions(func(tx *gorm.DB, values map[string]map[string]any) error {
			if err := lockMetadataMutation(tx); err != nil {
				return err
			}
			if err := deleteRecords(tx); err != nil {
				return err
			}
			for _, entries := range values {
				for name := range names {
					delete(entries, name)
				}
			}
			return nil
		})
	} else {
		err = metadataTransaction(deleteRecords)
	}
	if err != nil {
		return ModelDeleteResult{}, err
	}
	if result.UpdatedChannels > 0 {
		InitChannelCache()
	}
	RefreshPricing()
	return result, nil
}

func GetVendorModelCounts() (map[int64]int64, error) {
	var stats []struct {
		VendorID int64
		Count    int64
	}
	if err := DB.Model(&Model{}).
		Select("vendor_id as vendor_id, count(*) as count").
		Group("vendor_id").
		Scan(&stats).Error; err != nil {
		return nil, err
	}
	m := make(map[int64]int64, len(stats))
	for _, s := range stats {
		m[s.VendorID] = s.Count
	}
	return m, nil
}

func GetAllModels(offset int, limit int) ([]*Model, error) {
	models, _, err := SearchModels("", "", "", "", offset, limit)
	return models, err
}

func GetBoundChannelsByModelsMap(modelNames []string) (map[string][]BoundChannel, error) {
	result := make(map[string][]BoundChannel)
	if len(modelNames) == 0 {
		return result, nil
	}
	type row struct {
		Model     string
		ChannelId int
		Name      string
		Type      int
	}
	var rows []row
	err := DB.Table("channels").
		Select("abilities.model as model, abilities.channel_id as channel_id, channels.name as name, channels.type as type").
		Joins("JOIN abilities ON abilities.channel_id = channels.id").
		Where("abilities.model IN ? AND abilities.enabled = ?", modelNames, true).
		Distinct().
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.Model] = append(result[r.Model], BoundChannel{ChannelId: r.ChannelId, Name: r.Name, Type: r.Type})
	}
	return result, nil
}

// ModelConnection describes an enabled route independently of catalog visibility or price.
type ModelConnection struct {
	AbilityWithChannel
	ChannelName string `json:"channel_name"`
}

func GetModelConnections() ([]ModelConnection, error) {
	var connections []ModelConnection
	err := DB.Table("abilities").
		Select("abilities.*, channels.type as channel_type, channels.name as channel_name").
		Joins("JOIN channels ON abilities.channel_id = channels.id").
		Where("abilities.enabled = ? AND channels.status = ?", true, common.ChannelStatusEnabled).
		Order("abilities.model, abilities.channel_id").
		Scan(&connections).Error
	return connections, err
}

func normalizeLookupValues(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized
}

func GetPreferredModelOwnerChannelTypes(modelNames []string, groups []string) (map[string]int, error) {
	result := make(map[string]int)
	modelNames = normalizeLookupValues(modelNames)
	if len(modelNames) == 0 {
		return result, nil
	}

	type row struct {
		Model       string
		ChannelType int
	}
	var rows []row

	query := DB.Table("abilities").
		Select("abilities.model as model, channels.type as channel_type").
		Joins("JOIN channels ON abilities.channel_id = channels.id").
		Where("abilities.model IN ? AND abilities.enabled = ? AND channels.status = ?", modelNames, true, common.ChannelStatusEnabled).
		Order("COALESCE(abilities.priority, 0) DESC").
		Order("abilities.weight DESC").
		Order("abilities.channel_id ASC")

	groups = normalizeLookupValues(groups)
	if len(groups) > 0 {
		query = query.Where("abilities."+commonGroupCol+" IN ?", groups)
	}

	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}

	for _, r := range rows {
		if _, ok := result[r.Model]; ok {
			continue
		}
		result[r.Model] = r.ChannelType
	}
	return result, nil
}

func SearchModels(keyword string, vendor string, status string, syncOfficial string, offset int, limit int) ([]*Model, int64, error) {
	var models []*Model
	db := DB.Model(&Model{})
	if keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("model_name LIKE ? OR description LIKE ? OR tags LIKE ?", like, like, like)
	}
	if vendor != "" {
		if vid, err := strconv.Atoi(vendor); err == nil {
			db = db.Where("models.vendor_id = ?", vid)
		} else {
			db = db.Joins("JOIN vendors ON vendors.id = models.vendor_id").Where("vendors.name LIKE ?", "%"+vendor+"%")
		}
	}
	if statusValue, ok := parseModelStatusFilter(status); ok {
		db = db.Where("models.status = ?", statusValue)
	}
	if syncValue, ok := parseModelSyncFilter(syncOfficial); ok {
		db = db.Where("models.sync_official = ?", syncValue)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := db.Order("models.id DESC").Offset(offset).Limit(limit).Find(&models).Error; err != nil {
		return nil, 0, err
	}
	return models, total, nil
}

// parseModelStatusFilter maps UI/API status values to the models.status column.
// Returns ok=false when no status filter should be applied.
func parseModelStatusFilter(status string) (value int, ok bool) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "all":
		return 0, false
	case "enabled", "1":
		return 1, true
	case "disabled", "0":
		return 0, true
	default:
		n, err := strconv.Atoi(status)
		if err != nil {
			return 0, false
		}
		return n, true
	}
}

// parseModelSyncFilter maps UI/API sync values to the models.sync_official column.
// Returns ok=false when no sync filter should be applied.
func parseModelSyncFilter(syncOfficial string) (value int, ok bool) {
	switch strings.ToLower(strings.TrimSpace(syncOfficial)) {
	case "", "all":
		return 0, false
	case "yes", "1":
		return 1, true
	case "no", "0":
		return 0, true
	default:
		n, err := strconv.Atoi(syncOfficial)
		if err != nil {
			return 0, false
		}
		return n, true
	}
}

// modelContextWindowMap 缓存 modelName -> context_window（>0 才入缓存）。由
// updatePricing 每次从已展开的 metaMap 重建（refreshModelContextWindows），
// 与 endpoints/定价缓存同生命周期。relay 校验热路径直接查内存，避免每请求查 DB。
var (
	modelContextWindowLock sync.RWMutex
	modelContextWindowMap  = make(map[string]int)
)

// refreshModelContextWindows 从 updatePricing 已按 NameRule 展开的 metaMap 重建
// context_window 缓存。metaMap 的 key 即「模型名 → 元数据」（规则模型已展开到
// 实际挂载名），正好是校验时收到的 OriginModelName 集合。
func refreshModelContextWindows(metaMap map[string]*Model) {
	m := make(map[string]int, len(metaMap))
	for name, meta := range metaMap {
		if meta != nil && meta.ContextWindow != nil && *meta.ContextWindow > 0 {
			m[name] = *meta.ContextWindow
		}
	}
	modelContextWindowLock.Lock()
	modelContextWindowMap = m
	modelContextWindowLock.Unlock()
}

// GetModelContextWindow 返回模型配置的上下文窗口（token）；未配置返回 (0, false)。
// 渠道级覆盖 > 模型默认 > 不限制，见 ChannelModelSetting / ChannelModelContextWindow。
func GetModelContextWindow(modelName string) (int, bool) {
	modelContextWindowLock.RLock()
	defer modelContextWindowLock.RUnlock()
	cw, ok := modelContextWindowMap[modelName]
	return cw, ok
}
