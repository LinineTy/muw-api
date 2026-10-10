// @muw-owned
package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// 模型组（ModelGroup）：把"分组"从散落的 map key 变成实体，与用户组解耦。
// 用户组 →（可用）模型组 →（挂的）模型；最终可用 = 模型组挂的模型 ∩ 该模型组可用渠道上已分配的模型。
// ⚠️ 名字空间与用户组独立，允许同名。
type ModelGroup struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string `json:"name" gorm:"type:varchar(64);uniqueIndex"`
	DisplayName string `json:"display_name" gorm:"type:varchar(64)"`
	Remark      string `json:"remark" gorm:"type:varchar(255)"`
	Enabled     bool   `json:"enabled"`
	CreatedAt   int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (ModelGroup) TableName() string { return "model_groups" }

// ModelGroupModel：模型组挂的模型（清单）。是否真的可服务还要看渠道侧分配（见下）。
type ModelGroupModel struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ModelGroupId int    `json:"model_group_id" gorm:"uniqueIndex:idx_mgm_pair,priority:1"`
	ModelName    string `json:"model_name" gorm:"type:varchar(255);uniqueIndex:idx_mgm_pair,priority:2"`
	Enabled      bool   `json:"enabled"`
}

func (ModelGroupModel) TableName() string { return "model_group_models" }

// UserGroupModelGroup：用户组可用哪些模型组（今天这层由 GroupGroupRatio 的键兼职）。
type UserGroupModelGroup struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	UserGroup    string `json:"user_group" gorm:"type:varchar(64);uniqueIndex:idx_ugg_pair,priority:1"`
	ModelGroupId int    `json:"model_group_id" gorm:"uniqueIndex:idx_ugg_pair,priority:2"`
	Enabled      bool   `json:"enabled"`
}

func (UserGroupModelGroup) TableName() string { return "user_group_model_groups" }

// ChannelModelAssignment：渠道 × 模型组 × 模型 的分配与开关（今天 abilities 的显式化、可编辑）。
// 关掉一条 = 该渠道不再为这个模型组服务这个模型（例：同一模型只留给某个渠道）。
type ChannelModelAssignment struct {
	Id           int     `json:"id" gorm:"primaryKey;autoIncrement"`
	ChannelId    int     `json:"channel_id" gorm:"uniqueIndex:idx_cma_triple,priority:1"`
	ModelGroupId int     `json:"model_group_id" gorm:"uniqueIndex:idx_cma_triple,priority:2"`
	ModelName    string  `json:"model_name" gorm:"type:varchar(255);uniqueIndex:idx_cma_triple,priority:3"`
	Enabled      bool    `json:"enabled"`
	Priority     *int64  `json:"priority" gorm:"bigint;default:0;index"`
	Weight       uint    `json:"weight" gorm:"default:0;index"`
	Tag          *string `json:"tag" gorm:"index"`
}

func (ChannelModelAssignment) TableName() string { return "channel_model_assignments" }

// 限速维度。同一请求会在多个维度上同时受限，判定取"最严"（各维度取最小非零值）。
const (
	RateLimitScopeModelGroup     = "model_group"      // 每个用户在该模型组的默认额度
	RateLimitScopeChannelModel   = "channel_model"    // 渠道 × 模型：全站共享一个桶（保护上游）
	RateLimitScopeUser           = "user"             // 用户自身的总额度
	RateLimitScopeUserModelGroup = "user_model_group" // 某用户在某模型组的特殊额度
)

// RateLimit：四层限速。scope 决定哪些限定字段有意义；Rpm/Qps 为 0 表示不限。
// ⚠️ 不加唯一索引：唯一性在应用层判（SQL 的 NULL 在唯一索引里互不相等，跨方言不好使）。
type RateLimit struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Scope        string `json:"scope" gorm:"type:varchar(32);index"`
	ModelGroupId int    `json:"model_group_id" gorm:"index"`
	ChannelId    int    `json:"channel_id" gorm:"index"`
	ModelName    string `json:"model_name" gorm:"type:varchar(255)"`
	UserId       int    `json:"user_id" gorm:"index"`
	Rpm          int    `json:"rpm"`
	Qps          int    `json:"qps"`
	Enabled      bool   `json:"enabled"`
	UpdatedAt    int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (RateLimit) TableName() string { return "rate_limits" }

// ── 建表（幂等）─────────────────────────────────────────────
// 理由同其它 ensure*：DB 已是最新迁移戳时启动走"跳过 AutoMigrate"路径，需显式补表。

func ensureModelGroupTables(db *gorm.DB) error {
	tables := []struct {
		model any
		index string
		ddl   string
	}{
		{&ModelGroup{}, "idx_model_groups_name", "CREATE UNIQUE INDEX idx_model_groups_name ON model_groups (name)"},
		{&ModelGroupModel{}, "idx_mgm_pair", "CREATE UNIQUE INDEX idx_mgm_pair ON model_group_models (model_group_id, model_name)"},
		{&UserGroupModelGroup{}, "idx_ugg_pair", "CREATE UNIQUE INDEX idx_ugg_pair ON user_group_model_groups (user_group, model_group_id)"},
		{&ChannelModelAssignment{}, "idx_cma_triple", "CREATE UNIQUE INDEX idx_cma_triple ON channel_model_assignments (channel_id, model_group_id, model_name)"},
		{&RateLimit{}, "", ""},
	}
	for _, t := range tables {
		if !db.Migrator().HasTable(t.model) {
			if err := db.Migrator().CreateTable(t.model); err != nil {
				return err
			}
		}
		if t.index == "" {
			continue
		}
		if !db.Migrator().HasIndex(t.model, t.index) {
			if err := db.Exec(t.ddl).Error; err != nil {
				common.SysLog(fmt.Sprintf("create %s failed: %v", t.index, err))
			}
		}
	}
	return nil
}

// ── 存量回填（幂等）─────────────────────────────────────────
// 由 abilities（渠道声明展开的那层物化视图）反向建出模型组/挂载/分配三张表。
// 一次性：接管取渠道后 abilities 会降级为同步视图，本函数随之失效。

func legacyGroupNames(db *gorm.DB) ([]string, error) {
	set := map[string]bool{}
	if db.Migrator().HasTable(&Ability{}) {
		var groups []string
		if err := db.Model(&Ability{}).Distinct().Pluck("`group`", &groups).Error; err != nil {
			return nil, err
		}
		for _, g := range groups {
			if n := strings.TrimSpace(g); n != "" {
				set[n] = true
			}
		}
	}
	if db.Migrator().HasTable(&Channel{}) {
		var raw []string
		if err := db.Model(&Channel{}).Pluck("`group`", &raw).Error; err != nil {
			return nil, err
		}
		for _, line := range raw {
			for _, part := range strings.Split(line, ",") {
				if n := strings.TrimSpace(part); n != "" {
					set[n] = true
				}
			}
		}
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func BackfillModelGroupsFromLegacy(db *gorm.DB) error {
	if !db.Migrator().HasTable(&ModelGroup{}) {
		return nil
	}
	if !db.Migrator().HasTable(&Ability{}) {
		return nil
	}
	names, err := legacyGroupNames(db)
	if err != nil {
		return err
	}
	// 1) 模型组本体
	existing := map[string]int{}
	var rows []ModelGroup
	if err := db.Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		existing[r.Name] = r.Id
	}
	var toCreate []ModelGroup
	for _, n := range names {
		if _, ok := existing[n]; !ok {
			toCreate = append(toCreate, ModelGroup{Name: n, DisplayName: n, Enabled: true})
		}
	}
	if len(toCreate) > 0 {
		if err := db.CreateInBatches(toCreate, 100).Error; err != nil {
			return err
		}
		if err := db.Find(&rows).Error; err != nil {
			return err
		}
		existing = map[string]int{}
		for _, r := range rows {
			existing[r.Name] = r.Id
		}
	}
	// 2) 模型组挂的模型 + 3) 渠道 × 模型组 × 模型 分配（都源自 abilities）
	var abil []Ability
	if err := db.Find(&abil).Error; err != nil {
		return err
	}
	if len(abil) == 0 {
		return nil
	}
	pairSeen := map[string]bool{}
	var pairRows []ModelGroupModel
	if err := db.Find(&pairRows).Error; err != nil {
		return err
	}
	for _, r := range pairRows {
		pairSeen[fmt.Sprintf("%d\x00%s", r.ModelGroupId, r.ModelName)] = true
	}
	assignSeen := map[string]bool{}
	var assignRows []ChannelModelAssignment
	if err := db.Find(&assignRows).Error; err != nil {
		return err
	}
	for _, r := range assignRows {
		assignSeen[fmt.Sprintf("%d\x00%s\x00%d", r.ModelGroupId, r.ModelName, r.ChannelId)] = true
	}
	var newPairs []ModelGroupModel
	var newAssigns []ChannelModelAssignment
	for _, a := range abil {
		gid, ok := existing[strings.TrimSpace(a.Group)]
		if !ok {
			continue
		}
		pk := fmt.Sprintf("%d\x00%s", gid, a.Model)
		if !pairSeen[pk] {
			pairSeen[pk] = true
			newPairs = append(newPairs, ModelGroupModel{ModelGroupId: gid, ModelName: a.Model, Enabled: true})
		}
		ak := fmt.Sprintf("%d\x00%s\x00%d", gid, a.Model, a.ChannelId)
		if !assignSeen[ak] {
			assignSeen[ak] = true
			newAssigns = append(newAssigns, ChannelModelAssignment{
				ChannelId: a.ChannelId, ModelGroupId: gid, ModelName: a.Model, Enabled: a.Enabled,
				Priority: a.Priority, Weight: a.Weight, Tag: a.Tag,
			})
		}
	}
	if len(newPairs) > 0 {
		if err := db.CreateInBatches(newPairs, 200).Error; err != nil {
			return err
		}
	}
	if len(newAssigns) > 0 {
		if err := db.CreateInBatches(newAssigns, 200).Error; err != nil {
			return err
		}
	}
	common.SysLog(fmt.Sprintf("[model-group] 回填：模型组 +%d，挂载 +%d，渠道分配 +%d", len(toCreate), len(newPairs), len(newAssigns)))
	return nil
}

// ── 影子比对：新表算出的候选渠道 vs 旧 abilities 路径 ─────────────
// 接管取渠道（步骤②）之前用它证明两边等价。

type AssignmentDiff struct {
	Group  string `json:"group"`
	Model  string `json:"model"`
	Legacy []int  `json:"legacy"`
	Next   []int  `json:"next"`
}

func ShadowCompareAssignments(db *gorm.DB) ([]AssignmentDiff, error) {
	legacy := map[string][]int{}
	var abil []Ability
	if err := db.Model(&Ability{}).Where("enabled = ?", true).Find(&abil).Error; err != nil {
		return nil, err
	}
	for _, a := range abil {
		k := a.Group + "\x00" + a.Model
		legacy[k] = append(legacy[k], a.ChannelId)
	}
	next := map[string][]int{}
	var joins []struct {
		Group     string
		ModelName string
		ChannelId int
	}
	if err := db.Table("channel_model_assignments AS cma").
		Select("mg.name AS `group`, cma.model_name AS model_name, cma.channel_id AS channel_id").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Where("cma.enabled = ?", true).
		Scan(&joins).Error; err != nil {
		return nil, err
	}
	for _, j := range joins {
		k := j.Group + "\x00" + j.ModelName
		next[k] = append(next[k], j.ChannelId)
	}
	keys := map[string]bool{}
	for k := range legacy {
		keys[k] = true
	}
	for k := range next {
		keys[k] = true
	}
	diffs := []AssignmentDiff{}
	for k := range keys {
		l := legacy[k]
		n := next[k]
		sort.Ints(l)
		sort.Ints(n)
		if fmt.Sprint(l) != fmt.Sprint(n) {
			parts := strings.SplitN(k, "\x00", 2)
			diffs = append(diffs, AssignmentDiff{Group: parts[0], Model: parts[1], Legacy: l, Next: n})
		}
	}
	sort.Slice(diffs, func(i, j int) bool {
		if diffs[i].Group != diffs[j].Group {
			return diffs[i].Group < diffs[j].Group
		}
		return diffs[i].Model < diffs[j].Model
	})
	return diffs, nil
}

// ── 选路索引与新表之间的桥 ──────────────────────────────────

// LoadAssignmentIndex 读出 group → model → []channelId 的选路索引（只含启用的分配与启用的模型组）。
// ok=false 表示新表不可用或还没有数据 —— 调用方必须回退旧路径，否则回填未完成时会把整站选路清空。
func LoadAssignmentIndex() (map[string]map[string][]int, bool) {
	if DB == nil || !DB.Migrator().HasTable(&ChannelModelAssignment{}) || !DB.Migrator().HasTable(&ModelGroup{}) {
		return nil, false
	}
	var rows []struct {
		Name      string
		ModelName string
		ChannelId int
	}
	if err := DB.Table("channel_model_assignments AS cma").
		Select("mg.name AS name, cma.model_name AS model_name, cma.channel_id AS channel_id").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Where("cma.enabled = ? AND mg.enabled = ?", true, true).
		Scan(&rows).Error; err != nil {
		common.SysLog(fmt.Sprintf("[model-group] 读分配表失败，选路回退旧路径: %v", err))
		return nil, false
	}
	if len(rows) == 0 {
		return nil, false
	}
	index := make(map[string]map[string][]int)
	for _, r := range rows {
		if index[r.Name] == nil {
			index[r.Name] = make(map[string][]int)
		}
		index[r.Name][r.ModelName] = append(index[r.Name][r.ModelName], r.ChannelId)
	}
	return index, true
}

// 渠道的 Group × Models 展开成"应当存在的分配"（与 abilities 的展开规则一致：
// 跳过渠道内被单独禁用的模型）。
func desiredAssignmentsForChannel(channel *Channel) [][2]string {
	pairs := make([][2]string, 0, 16)
	seen := map[string]bool{}
	for group := range strings.SplitSeq(channel.Group, ",") {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		for _, model := range channel.GetModels() {
			if channel.DisabledModels[model] {
				continue
			}
			k := group + "\x00" + model
			if seen[k] {
				continue
			}
			seen[k] = true
			pairs = append(pairs, [2]string{group, model})
		}
	}
	return pairs
}

// SyncAssignmentsForChannel 让分配表跟上渠道的 Group/Models 字段：
// 缺的补一条（enabled）、多的删掉，**已存在的保留其 enabled**（手工关掉的那条不该被渠道保存重新打开）。
func SyncAssignmentsForChannel(tx *gorm.DB, channel *Channel) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if useDB == nil || !useDB.Migrator().HasTable(&ChannelModelAssignment{}) {
		return nil
	}
	groupIds, err := modelGroupIdsByName(useDB)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	var rows []ChannelModelAssignment
	if err := useDB.Where("channel_id = ?", channel.Id).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		existing[fmt.Sprintf("%d\x00%s", r.ModelGroupId, r.ModelName)] = true
	}
	want := map[string]bool{}
	var toCreate []ChannelModelAssignment
	for _, p := range desiredAssignmentsForChannel(channel) {
		gid, ok := groupIds[p[0]]
		if !ok {
			// 渠道声明了一个还没有对应模型组的组名：建出来（组名空间以渠道声明为准之一）
			mg := ModelGroup{Name: p[0], DisplayName: p[0], Enabled: true}
			if err := useDB.Create(&mg).Error; err != nil {
				return err
			}
			groupIds[p[0]] = mg.Id
			gid = mg.Id
		}
		k := fmt.Sprintf("%d\x00%s", gid, p[1])
		want[k] = true
		if !existing[k] {
			toCreate = append(toCreate, ChannelModelAssignment{ChannelId: channel.Id, ModelGroupId: gid, ModelName: p[1], Enabled: true})
		}
	}
	if len(toCreate) > 0 {
		if err := useDB.CreateInBatches(toCreate, 200).Error; err != nil {
			return err
		}
	}
	for _, r := range rows {
		if !want[fmt.Sprintf("%d\x00%s", r.ModelGroupId, r.ModelName)] {
			if err := useDB.Where("id = ?", r.Id).Delete(&ChannelModelAssignment{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func modelGroupIdsByName(db *gorm.DB) (map[string]int, error) {
	var groups []ModelGroup
	if err := db.Find(&groups).Error; err != nil {
		return nil, err
	}
	ids := make(map[string]int, len(groups))
	for _, g := range groups {
		ids[g.Name] = g.Id
	}
	return ids, nil
}

// SetAssignmentEnabled 单条开关（管理端点一下）：改分配表，同时把 abilities 里对应的那条
// 物化行跟着改 —— 让所有仍读 abilities 的路径（渠道测速、模型清单等）看到同一件事。
func SetAssignmentEnabled(channelId int, groupName, modelName string, enabled bool) error {
	if DB == nil || !DB.Migrator().HasTable(&ChannelModelAssignment{}) {
		return fmt.Errorf("distribution table not ready")
	}
	ids, err := modelGroupIdsByName(DB)
	if err != nil {
		return err
	}
	gid, ok := ids[groupName]
	if !ok {
		return fmt.Errorf("model group %q not found", groupName)
	}
	res := DB.Model(&ChannelModelAssignment{}).
		Where("channel_id = ? AND model_group_id = ? AND model_name = ?", channelId, gid, modelName).
		Update("enabled", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("assignment %d/%s/%s not found", channelId, groupName, modelName)
	}
	return DB.Model(&Ability{}).
		Where("channel_id = ? AND `group` = ? AND model = ?", channelId, groupName, modelName).
		Update("enabled", enabled).Error
}

// DeleteAssignmentsForChannel 渠道删除时清掉它的分配。
func DeleteAssignmentsForChannel(tx *gorm.DB, channelId int) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if useDB == nil || !useDB.Migrator().HasTable(&ChannelModelAssignment{}) {
		return nil
	}
	return useDB.Where("channel_id = ?", channelId).Delete(&ChannelModelAssignment{}).Error
}
