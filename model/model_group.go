// @muw-owned
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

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

// 限速维度。同一请求命中的每条限速各自判定（各自计数、各自窗口），任一超限即 429。
const (
	// 全站共享桶：同一对象的全部请求共用一个桶（不看用户），用于保护上游。
	RateLimitScopeModel             = "model"               // 模型全站桶：该模型所有渠道合计
	RateLimitScopeChannel           = "channel"             // 渠道全站桶：该渠道所有模型合计
	RateLimitScopeChannelModel      = "channel_model"       // 渠道 × 模型
	RateLimitScopeChannelModelGroup = "channel_model_group" // 渠道 × 模型组
	RateLimitScopeAccount           = "account"             // 账户全站桶：该账户的所有渠道合计
	RateLimitScopeAccountModel      = "account_model"       // 账户 × 模型

	// 用户侧：每个用户各自一个桶（改口径要动这里的两份 Rules 函数）。
	RateLimitScopeUser             = "user"               // 用户自身的额度；user_id=0 表示对所有用户
	RateLimitScopeUserGroup        = "user_group"         // 用户组额度（按 token/用户组名匹配）
	RateLimitScopeModelGroup       = "model_group"        // 每个用户在该模型组的默认额度
	RateLimitScopeUserModelGroup   = "user_model_group"   // 某用户在某模型组的特殊额度
	RateLimitScopeUserModel        = "user_model"         // 某用户在某模型上的额度（不分渠道）
	RateLimitScopeUserChannel      = "user_channel"       // 某用户在某渠道上的额度（不分模型）
	RateLimitScopeUserChannelModel = "user_channel_model" // 某用户在某渠道某模型上的额度（最严一层）
)

// RateLimit：限速表。scope 决定哪些限定字段有意义；数值为 0 表示该指标不限。
// 计量口径：Rpm/Qps 是"总请求"的每分钟/每秒上限；窗口档（Window*）是任意长度的窗口，
// 用 WindowTotal 限总请求、WindowSuccess 限成功请求（只有成功才计数）；Concurrency 是
// 同时在飞的请求数上限（超限直接 429，不排队不等）。
// ⚠️ 不加唯一索引：唯一性在应用层判（SQL 的 NULL 在唯一索引里互不相等，跨方言不好使）。
type RateLimit struct {
	Id            int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Scope         string `json:"scope" gorm:"type:varchar(32);index"`
	ModelGroupId  int    `json:"model_group_id" gorm:"index"`
	GroupName     string `json:"group_name" gorm:"type:varchar(64);index"`
	ChannelId     int    `json:"channel_id" gorm:"index"`
	AccountId     int    `json:"account_id" gorm:"index"`
	ModelName     string `json:"model_name" gorm:"type:varchar(255)"`
	UserId        int    `json:"user_id" gorm:"index"`
	Rpm           int    `json:"rpm"`
	Qps           int    `json:"qps"`
	WindowSeconds int    `json:"window_seconds"`
	WindowTotal   int    `json:"window_total"`
	WindowSuccess int    `json:"window_success"`
	Concurrency   int    `json:"concurrency"`
	Enabled       bool   `json:"enabled"`
	UpdatedAt     int64  `json:"updated_at" gorm:"autoUpdateTime"`

	// 仅列表展示用（不落库）：这条限的是哪个渠道 / 用户 / 账户。
	ChannelName string `json:"channel_name" gorm:"-"`
	UserName    string `json:"user_name" gorm:"-"`
	AccountName string `json:"account_name" gorm:"-"`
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
	return ensureRateLimitColumns(db)
}

// ensureRateLimitColumns 补限速表新增的列（存量库会跳过 AutoMigrate）。
func ensureRateLimitColumns(db *gorm.DB) error {
	for _, name := range []string{"group_name", "window_seconds", "window_total", "window_success", "concurrency", "account_id"} {
		if db.Migrator().HasColumn(&RateLimit{}, name) {
			continue
		}
		if err := db.Migrator().AddColumn(&RateLimit{}, name); err != nil {
			return err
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
		existing[groupNameSyncKey(r.Name)] = r.Id
	}
	var toCreate []ModelGroup
	for _, n := range names {
		if _, ok := existing[groupNameSyncKey(n)]; !ok {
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
			existing[groupNameSyncKey(r.Name)] = r.Id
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
	assignSeenKey := func(gid int, model string, channelId int) string {
		return fmt.Sprintf("%s\x00%d", groupModelSyncKey(gid, model), channelId)
	}
	pairSeen := map[string]bool{}
	var pairRows []ModelGroupModel
	if err := db.Find(&pairRows).Error; err != nil {
		return err
	}
	for _, r := range pairRows {
		pairSeen[groupModelSyncKey(r.ModelGroupId, r.ModelName)] = true
	}
	assignSeen := map[string]bool{}
	var assignRows []ChannelModelAssignment
	if err := db.Find(&assignRows).Error; err != nil {
		return err
	}
	for _, r := range assignRows {
		assignSeen[assignSeenKey(r.ModelGroupId, r.ModelName, r.ChannelId)] = true
	}
	var newPairs []ModelGroupModel
	var newAssigns []ChannelModelAssignment
	for _, a := range abil {
		gid, ok := existing[groupNameSyncKey(a.Group)]
		if !ok {
			continue
		}
		pk := groupModelSyncKey(gid, a.Model)
		if !pairSeen[pk] {
			pairSeen[pk] = true
			newPairs = append(newPairs, ModelGroupModel{ModelGroupId: gid, ModelName: a.Model, Enabled: true})
		}
		ak := assignSeenKey(gid, a.Model, a.ChannelId)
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
		Name         string
		ModelName    string
		ChannelId    int
		ChannelGroup string
	}
	// 挂载层是"这个组还给不给用这个模型"的总开关（model_group_models.enabled）：
	// 关掉的模型不进选路索引；缺挂载行的老数据按可用处理，避免升级瞬间掉模型。
	if err := DB.Table("channel_model_assignments AS cma").
		Select("mg.name AS name, cma.model_name AS model_name, cma.channel_id AS channel_id, "+
			"COALESCE(c.`group`, '') AS channel_group").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Joins("JOIN channels c ON c.id = cma.channel_id").
		Joins("LEFT JOIN model_group_models mgm ON mgm.model_group_id = cma.model_group_id AND mgm.model_name = cma.model_name").
		Where("cma.enabled = ? AND mg.enabled = ? AND (mgm.id IS NULL OR mgm.enabled = ?)", true, true, true).
		Scan(&rows).Error; err != nil {
		common.SysLog(fmt.Sprintf("[model-group] 读分配表失败，选路回退旧路径: %v", err))
		return nil, false
	}
	if len(rows) == 0 {
		// 一条都查不到有两种可能：分配表还没回填（要回退旧路径），
		// 或者全被挂载开关关掉了（不能回退，否则关掉等于没关）。
		var total int64
		if err := DB.Model(&ChannelModelAssignment{}).Count(&total).Error; err != nil || total == 0 {
			return nil, false
		}
	}
	index := make(map[string]map[string][]int)
	for _, r := range rows {
		// 声明即授权：渠道没声明这个组，就算分配表里有行也不许服务（历史越权行不再生效）。
		if !channelDeclaresGroup(r.ChannelGroup, r.Name) {
			continue
		}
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

// groupModelSyncKey 是「模型组 × 模型」在库里的同一性判据。
// 唯一索引（idx_cma_triple / idx_mgm_pair）建在 utf8mb4_0900_ai_ci 上 —— 大小写不敏感，
// 所以 `MiMo-V2.6-Flash` 与 `Mimo-V2.6-Flash` 在库里是同一条。Go 侧按字节精确比较会把它们
// 当成两条，于是重复 INSERT 直接撞 1062。所有"这条是不是已经有了"的判断都必须过这个键。
// 只归一大小写：模型清单里的写法差异实际只有大小写，重音之类不会出现。
func groupModelSyncKey(groupId int, model string) string {
	return fmt.Sprintf("%d\x00%s", groupId, strings.ToLower(model))
}

// groupNameSyncKey 同上，用于模型组名（idx_model_groups_name 同样是 ci 索引）。
func groupNameSyncKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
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
	existing := map[string]ChannelModelAssignment{}
	var rows []ChannelModelAssignment
	if err := useDB.Where("channel_id = ?", channel.Id).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		existing[groupModelSyncKey(r.ModelGroupId, r.ModelName)] = r
	}
	want := map[string]bool{}
	wantedMounts := map[string]ModelGroupModel{}
	var toCreate []ChannelModelAssignment
	var toRename []ChannelModelAssignment
	for _, p := range desiredAssignmentsForChannel(channel) {
		gid, ok := groupIds[groupNameSyncKey(p[0])]
		if !ok {
			// 渠道声明了一个还没有对应模型组的组名：建出来（组名空间以渠道声明为准之一）
			mg := ModelGroup{Name: p[0], DisplayName: p[0], Enabled: true}
			if err := useDB.Create(&mg).Error; err != nil {
				return err
			}
			groupIds[groupNameSyncKey(p[0])] = mg.Id
			gid = mg.Id
		}
		k := groupModelSyncKey(gid, p[1])
		if want[k] {
			// 同一份声明里再出现只差大小写的同名模型：库里认它们是同一条，不能插两次。
			continue
		}
		want[k] = true
		wantedMounts[k] = ModelGroupModel{ModelGroupId: gid, ModelName: p[1], Enabled: true}
		if r, ok := existing[k]; ok {
			// 已经有了、只是写法不同：以渠道声明为准把存量拼写改过来，
			// 否则两种写法会一直并存（渠道页显示一套、分配表存一套）。
			if r.ModelName != p[1] {
				toRename = append(toRename, ChannelModelAssignment{Id: r.Id, ModelName: p[1]})
			}
			continue
		}
		toCreate = append(toCreate, ChannelModelAssignment{ChannelId: channel.Id, ModelGroupId: gid, ModelName: p[1], Enabled: true})
	}
	for _, r := range toRename {
		if err := useDB.Model(&ChannelModelAssignment{}).Where("id = ?", r.Id).
			Update("model_name", r.ModelName).Error; err != nil {
			return err
		}
	}
	if len(toCreate) > 0 {
		if err := useDB.CreateInBatches(toCreate, 200).Error; err != nil {
			return err
		}
	}

	// 渠道声明供货时顺带把 (模型组 × 模型) 挂进该组的挂载清单（只增不减）：
	// 模型组页的「模型数」与「挂的模型」列表都读这张表，不补就会出现“分配有、清单空”的不一致。
	// 删除仍交人工在模型组页做 —— 一条渠道不再供某模型时，别的渠道可能还挂着它。
	if len(wantedMounts) > 0 {
		gidSet := map[int]bool{}
		for _, mount := range wantedMounts {
			gidSet[mount.ModelGroupId] = true
		}
		gids := make([]int, 0, len(gidSet))
		for gid := range gidSet {
			gids = append(gids, gid)
		}
		var mounted []ModelGroupModel
		if err := useDB.Where("model_group_id IN ?", gids).Find(&mounted).Error; err != nil {
			return err
		}
		have := map[string]ModelGroupModel{}
		for _, mount := range mounted {
			have[groupModelSyncKey(mount.ModelGroupId, mount.ModelName)] = mount
		}
		var toMount []ModelGroupModel
		var toRenameMounts []ModelGroupModel
		for k, mount := range wantedMounts {
			if row, ok := have[k]; ok {
				// 同一条挂载（ci 索引）只是写法不同：跟着渠道声明改写法，不再插一条。
				if row.ModelName != mount.ModelName {
					toRenameMounts = append(toRenameMounts, ModelGroupModel{Id: row.Id, ModelName: mount.ModelName})
				}
				continue
			}
			toMount = append(toMount, mount)
		}
		for _, mount := range toRenameMounts {
			if err := useDB.Model(&ModelGroupModel{}).Where("id = ?", mount.Id).
				Update("model_name", mount.ModelName).Error; err != nil {
				return err
			}
		}
		if len(toMount) > 0 {
			if err := useDB.CreateInBatches(toMount, 200).Error; err != nil {
				return err
			}
		}
	}
	affected := map[int]bool{}
	for _, r := range rows {
		if !want[groupModelSyncKey(r.ModelGroupId, r.ModelName)] {
			if err := useDB.Where("id = ?", r.Id).Delete(&ChannelModelAssignment{}).Error; err != nil {
				return err
			}
			affected[r.ModelGroupId] = true
		}
	}
	for _, mount := range wantedMounts {
		affected[mount.ModelGroupId] = true
	}
	if len(affected) > 0 {
		ids := make([]int, 0, len(affected))
		for gid := range affected {
			ids = append(ids, gid)
		}
		// 挂载清单跟分配表双向对齐：一个 (组, 模型) 连一条分配都不剩了，挂载行就没必要留。
		if err := ReconcileModelGroupMountsForGroups(useDB, ids); err != nil {
			return err
		}
	}
	return nil
}

// modelGroupIdsByName 返回「组名（归一大小写后）→ 组 id」。
// 组名唯一索引 idx_model_groups_name 同样建在 ci 排序规则上，所以查表必须按归一后的名字：
// 否则渠道把组名写成 `Entirety` 时会被当成"没这个组"，再去建一条，直接撞 1062。
func modelGroupIdsByName(db *gorm.DB) (map[string]int, error) {
	var groups []ModelGroup
	if err := db.Find(&groups).Error; err != nil {
		return nil, err
	}
	ids := make(map[string]int, len(groups))
	for _, g := range groups {
		ids[groupNameSyncKey(g.Name)] = g.Id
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
	gid, ok := ids[groupNameSyncKey(groupName)]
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
	var groupIds []int
	if err := useDB.Model(&ChannelModelAssignment{}).Where("channel_id = ?", channelId).
		Distinct().Pluck("model_group_id", &groupIds).Error; err != nil {
		return err
	}
	if err := useDB.Where("channel_id = ?", channelId).Delete(&ChannelModelAssignment{}).Error; err != nil {
		return err
	}
	return ReconcileModelGroupMountsForGroups(useDB, groupIds)
}

// ReconcileModelGroupMountsForGroups 让挂载清单对齐分配表（双向）：
//   - 某个 (模型组, 模型) 已经没有任何渠道分配行 => 删掉挂载行（"渠道都没了，模型留着干啥"）
//   - 有分配行但缺挂载行 => 补回来（enabled=true）
//
// 只认分配行、不看 enabled：手动关掉的分配行也是"这条渠道还供着它"的证据。
func ReconcileModelGroupMountsForGroups(tx *gorm.DB, groupIds []int) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if useDB == nil || len(groupIds) == 0 || !useDB.Migrator().HasTable(&ChannelModelAssignment{}) ||
		!useDB.Migrator().HasTable(&ModelGroupModel{}) {
		return nil
	}
	for _, gid := range groupIds {
		var mounts []ModelGroupModel
		if err := useDB.Where("model_group_id = ?", gid).Find(&mounts).Error; err != nil {
			return err
		}
		var served []string
		if err := useDB.Model(&ChannelModelAssignment{}).Where("model_group_id = ?", gid).
			Distinct().Pluck("model_name", &served).Error; err != nil {
			return err
		}
		servedSet := make(map[string]bool, len(served))
		for _, n := range served {
			servedSet[groupModelSyncKey(gid, n)] = true
		}
		declared := make(map[string]bool, len(mounts))
		removeIds := make([]int, 0, len(mounts))
		for _, m := range mounts {
			declared[groupModelSyncKey(gid, m.ModelName)] = true
			if !servedSet[groupModelSyncKey(gid, m.ModelName)] {
				removeIds = append(removeIds, m.Id)
			}
		}
		if len(removeIds) > 0 {
			if err := useDB.Where("id IN ?", removeIds).Delete(&ModelGroupModel{}).Error; err != nil {
				return err
			}
		}
		add := make([]ModelGroupModel, 0, len(served))
		for _, n := range served {
			if !declared[groupModelSyncKey(gid, n)] {
				add = append(add, ModelGroupModel{ModelGroupId: gid, ModelName: n, Enabled: true})
			}
		}
		if len(add) > 0 {
			if err := useDB.CreateInBatches(add, 200).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ReconcileModelGroupMounts 全量对账（启动时跑，幂等）。
func ReconcileModelGroupMounts(tx *gorm.DB) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if useDB == nil {
		return nil
	}
	var ids []int
	if err := useDB.Model(&ModelGroup{}).Pluck("id", &ids).Error; err != nil {
		return err
	}
	return ReconcileModelGroupMountsForGroups(useDB, ids)
}

// ReconcileAuthorizedBindings 清掉越权与残留的绑定：
//   - 渠道已不存在的 abilities / 分配行（历史删除路径漏清的）
//   - 渠道并没有声明该模型组，却在该组留下的分配行（"内部组渠道"被公开组用掉的那种）
//
// 声明即授权：没声明就不许服务。清完分配后会连带回收失去最后一条分配的挂载行。
func ReconcileAuthorizedBindings(tx *gorm.DB) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if useDB == nil {
		return nil
	}
	if useDB.Migrator().HasTable(&Ability{}) {
		if err := useDB.Where("channel_id NOT IN (?)", useDB.Model(&Channel{}).Select("id")).
			Delete(&Ability{}).Error; err != nil {
			return err
		}
	}
	if !useDB.Migrator().HasTable(&ChannelModelAssignment{}) {
		return nil
	}
	if err := useDB.Where("channel_id NOT IN (?)", useDB.Model(&Channel{}).Select("id")).
		Delete(&ChannelModelAssignment{}).Error; err != nil {
		return err
	}

	var groups []ModelGroup
	if err := useDB.Find(&groups).Error; err != nil {
		return err
	}
	groupNames := make(map[int]string, len(groups))
	for _, g := range groups {
		groupNames[g.Id] = g.Name
	}
	var channels []Channel
	if err := useDB.Select("id", "`group`").Find(&channels).Error; err != nil {
		return err
	}
	channelGroups := make(map[int]string, len(channels))
	for _, c := range channels {
		channelGroups[c.Id] = c.Group
	}

	var assigns []ChannelModelAssignment
	if err := useDB.Select("id", "model_group_id", "channel_id").Find(&assigns).Error; err != nil {
		return err
	}
	affected := map[int]bool{}
	var dropAssign []int
	for _, r := range assigns {
		name, ok := groupNames[r.ModelGroupId]
		if !ok || !channelDeclaresGroup(channelGroups[r.ChannelId], name) {
			dropAssign = append(dropAssign, r.Id)
			affected[r.ModelGroupId] = true
		}
	}
	if len(dropAssign) > 0 {
		if err := useDB.Where("id IN ?", dropAssign).Delete(&ChannelModelAssignment{}).Error; err != nil {
			return err
		}
	}
	if len(affected) > 0 {
		ids := make([]int, 0, len(affected))
		for gid := range affected {
			ids = append(ids, gid)
		}
		if err := ReconcileModelGroupMountsForGroups(useDB, ids); err != nil {
			return err
		}
	}

	var abilities []Ability
	if err := useDB.Select("`group`", "model", "channel_id").Find(&abilities).Error; err != nil {
		return err
	}
	// abilities 是 (group, model, channel_id) 复合主键，没有自增 id，只能按三元组删。
	for _, a := range abilities {
		if channelDeclaresGroup(channelGroups[a.ChannelId], a.Group) {
			continue
		}
		if err := useDB.Where("`group` = ? AND model = ? AND channel_id = ?", a.Group, a.Model, a.ChannelId).
			Delete(&Ability{}).Error; err != nil {
			return err
		}
	}
	return nil
}

// SetModelGroupModelEnabled 单条"这个组还给不给用这个模型"。
// 只改挂载开关，不动渠道勾选（分配行）—— 关掉再打开，回到关之前的样子。
func SetModelGroupModelEnabled(groupId int, modelName string, enabled bool) error {
	if DB == nil || groupId <= 0 || modelName == "" {
		return fmt.Errorf("参数错误")
	}
	var count int64
	if err := DB.Model(&ModelGroupModel{}).
		Where("model_group_id = ? AND model_name = ?", groupId, modelName).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("模型 %q 不在这个组的挂载清单里", modelName)
	}
	// 注意：不能拿 UPDATE 的 RowsAffected 判断"行在不在" —— MySQL 对同值更新返回 0，
	// 前端连点两下或状态已经一致时会误报"不在清单里"。
	return DB.Model(&ModelGroupModel{}).
		Where("model_group_id = ? AND model_name = ?", groupId, modelName).
		Update("enabled", enabled).Error
}

// ModelGroupMountView 挂载清单的一行：模型名 + 本组是否给它用。
type ModelGroupMountView struct {
	ModelName string `json:"model_name"`
	Enabled   bool   `json:"enabled"`
}

// ListModelGroupMounts 管理面读挂载清单（带开关状态）。
func ListModelGroupMounts(groupId int) ([]ModelGroupMountView, error) {
	var rows []ModelGroupModel
	if err := DB.Where("model_group_id = ?", groupId).Order("model_name asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	views := make([]ModelGroupMountView, 0, len(rows))
	for _, r := range rows {
		views = append(views, ModelGroupMountView{ModelName: r.ModelName, Enabled: r.Enabled})
	}
	return views, nil
}

// ── 管理面用的查询/写入（供 controller 调用）────────────────────

type ModelGroupWithStats struct {
	ModelGroup
	ModelCount      int64 `json:"model_count" gorm:"-"`
	AssignmentCount int64 `json:"assignment_count" gorm:"-"`
}

func ListModelGroupsWithStats() ([]ModelGroupWithStats, error) {
	var groups []ModelGroupWithStats
	if err := DB.Order("name asc").Find(&groups).Error; err != nil {
		return nil, err
	}
	for i := range groups {
		if err := DB.Model(&ModelGroupModel{}).Where("model_group_id = ?", groups[i].Id).Count(&groups[i].ModelCount).Error; err != nil {
			return nil, err
		}
		if err := DB.Model(&ChannelModelAssignment{}).Where("model_group_id = ?", groups[i].Id).Count(&groups[i].AssignmentCount).Error; err != nil {
			return nil, err
		}
	}
	return groups, nil
}

// SaveModelGroup 建/改模型组。改名会连带把引用它的分配与"用户组可用"关系一起搬走（按 id 关联，无需搬）。
func SaveModelGroup(in ModelGroup) (ModelGroup, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return in, fmt.Errorf("模型组名不能为空")
	}
	if in.Id <= 0 {
		var exist ModelGroup
		if err := DB.Where("name = ?", name).First(&exist).Error; err == nil {
			return exist, fmt.Errorf("模型组 %q 已存在", name)
		}
		in.Name = name
		if in.DisplayName == "" {
			in.DisplayName = name
		}
		if err := DB.Create(&in).Error; err != nil {
			return in, err
		}
		return in, nil
	}
	var cur ModelGroup
	if err := DB.First(&cur, in.Id).Error; err != nil {
		return in, err
	}
	if name != cur.Name {
		// 组名是 abilities、渠道声明、令牌分组共用的那把钥匙：改名会让物化视图与分配表脱钩。
		// 界面已经禁掉改名，这里也不放行；要换名字就新建一个组再搬过去。
		return in, fmt.Errorf("模型组名不能改（要换名字请新建一个组）")
	}
	cur.DisplayName = in.DisplayName
	cur.Remark = in.Remark
	cur.Enabled = in.Enabled
	if err := DB.Save(&cur).Error; err != nil {
		return cur, err
	}
	return cur, nil
}

// DeleteModelGroup 只在没有渠道还在用它的时候允许删。
func DeleteModelGroup(id int) error {
	var used int64
	if err := DB.Model(&ChannelModelAssignment{}).Where("model_group_id = ?", id).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("还有 %d 条渠道分配引用这个模型组，先清掉再删", used)
	}
	if err := DB.Where("model_group_id = ?", id).Delete(&ModelGroupModel{}).Error; err != nil {
		return err
	}
	if err := DB.Where("model_group_id = ?", id).Delete(&UserGroupModelGroup{}).Error; err != nil {
		return err
	}
	return DB.Delete(&ModelGroup{}, id).Error
}

func GetModelGroupModelNames(groupId int) ([]string, error) {
	var rows []ModelGroupModel
	if err := DB.Where("model_group_id = ?", groupId).Order("model_name asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.ModelName)
	}
	return names, nil
}

// SetModelGroupModelNames 整体替换"模型组挂的模型"清单，并让选路跟着动 ——
// 可用性 = 清单 ∩ 渠道侧分配，所以进出清单必须落到分配表上，否则"取消挂载"看着生效、
// 实际照样被服务（选路只读分配表）：
//   - 取消挂载：把该模型的分配行置 false（行留着，方便回勾）
//   - 重新挂载：把该模型原先关掉的分配行打开
//
// 只处理"进出清单"这两个转移：模型一直挂在清单里时，单条渠道的手工开关（"服务渠道"里点的）不动。
// abilities 是仍被其它路径读的物化视图，跟着改同一个事实。
func SetModelGroupModelNames(groupId int, names []string) error {
	var g ModelGroup
	if err := DB.First(&g, groupId).Error; err != nil {
		return err
	}
	seen := map[string]bool{}
	var rows []ModelGroupModel
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		rows = append(rows, ModelGroupModel{ModelGroupId: groupId, ModelName: n, Enabled: true})
	}
	var current []ModelGroupModel
	if err := DB.Where("model_group_id = ?", groupId).Find(&current).Error; err != nil {
		return err
	}
	wasMounted := make(map[string]bool, len(current))
	for _, r := range current {
		wasMounted[r.ModelName] = true
	}
	var removed, added []string
	for name := range wasMounted {
		if !seen[name] {
			removed = append(removed, name)
		}
	}
	for name := range seen {
		if !wasMounted[name] {
			added = append(added, name)
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("model_group_id = ?", groupId).Delete(&ModelGroupModel{}).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := tx.CreateInBatches(rows, 200).Error; err != nil {
				return err
			}
		}
		if err := applyMountChangeToAssignments(tx, groupId, g.Name, removed, added); err != nil {
			return err
		}
		return nil
	})
}

// applyMountChangeToAssignments 把"进出挂载清单"落到分配表与 abilities 上。
func applyMountChangeToAssignments(tx *gorm.DB, groupId int, groupName string, removed, added []string) error {
	if tx.Migrator().HasTable(&ChannelModelAssignment{}) {
		if len(removed) > 0 {
			if err := tx.Model(&ChannelModelAssignment{}).
				Where("model_group_id = ? AND model_name in ?", groupId, removed).
				Update("enabled", false).Error; err != nil {
				return err
			}
		}
		if len(added) > 0 {
			if err := tx.Model(&ChannelModelAssignment{}).
				Where("model_group_id = ? AND model_name in ?", groupId, added).
				Update("enabled", true).Error; err != nil {
				return err
			}
		}
	}
	if !tx.Migrator().HasTable(&Ability{}) {
		return nil
	}
	if len(removed) > 0 {
		if err := tx.Model(&Ability{}).Where("`group` = ? AND model in ?", groupName, removed).
			Update("enabled", false).Error; err != nil {
			return err
		}
	}
	if len(added) > 0 {
		if err := tx.Model(&Ability{}).Where("`group` = ? AND model in ?", groupName, added).
			Update("enabled", true).Error; err != nil {
			return err
		}
	}
	return nil
}

// GetUserGroupModelGroupNames 返回该用户组被分配的模型组名（只含启用的模型组，按 id 稳定排序）。
// DB 未就绪或没有任何分配时返回空，调用方据此回退旧逻辑。
func GetUserGroupModelGroupNames(userGroup string) []string {
	if DB == nil || userGroup == "" {
		return nil
	}
	ids, err := GetUserGroupModelGroupIds(userGroup)
	if err != nil || len(ids) == 0 {
		return nil
	}
	var groups []ModelGroup
	if err := DB.Where("id IN ? AND enabled = ?", ids, true).Order("id").Find(&groups).Error; err != nil {
		return nil
	}
	names := make([]string, 0, len(groups))
	for _, group := range groups {
		names = append(names, group.Name)
	}
	return names
}

// ModelGroupExists 判断某个名字是否是启用中的模型组（分家后"分组值"就是模型组名）。
func ModelGroupExists(name string) bool {
	if DB == nil || name == "" {
		return false
	}
	var count int64
	if err := DB.Model(&ModelGroup{}).Where("name = ? AND enabled = ?", name, true).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func GetUserGroupModelGroupIds(userGroup string) ([]int, error) {
	var rows []UserGroupModelGroup
	if err := DB.Where("user_group = ?", userGroup).Order("model_group_id asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ModelGroupId)
	}
	return ids, nil
}

func SetUserGroupModelGroupIds(userGroup string, ids []int) error {
	userGroup = strings.TrimSpace(userGroup)
	if userGroup == "" {
		return fmt.Errorf("用户组名不能为空")
	}
	seen := map[int]bool{}
	var rows []UserGroupModelGroup
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		rows = append(rows, UserGroupModelGroup{UserGroup: userGroup, ModelGroupId: id, Enabled: true})
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_group = ?", userGroup).Delete(&UserGroupModelGroup{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.CreateInBatches(rows, 200).Error
	})
}

type AssignmentView struct {
	ChannelId    int     `json:"channel_id"`
	ChannelName  string  `json:"channel_name"`
	ModelGroupId int     `json:"model_group_id"`
	GroupName    string  `json:"group_name"`
	ModelName    string  `json:"model_name"`
	Enabled      bool    `json:"enabled"`
	Priority     *int64  `json:"priority"`
	Weight       uint    `json:"weight"`
	Tag          *string `json:"tag"`
}

// ListAssignments 按渠道或按模型组列出分配（管理界面用）。
func ListAssignments(channelId, modelGroupId int) ([]AssignmentView, error) {
	q := DB.Table("channel_model_assignments AS cma").
		Select("cma.channel_id AS channel_id, ch.name AS channel_name, cma.model_group_id AS model_group_id, mg.name AS group_name, cma.model_name AS model_name, cma.enabled AS enabled, cma.priority AS priority, cma.weight AS weight, cma.tag AS tag").
		Joins("JOIN model_groups mg ON mg.id = cma.model_group_id").
		Joins("LEFT JOIN channels ch ON ch.id = cma.channel_id")
	if channelId > 0 {
		q = q.Where("cma.channel_id = ?", channelId)
	}
	if modelGroupId > 0 {
		q = q.Where("cma.model_group_id = ?", modelGroupId)
	}
	var rows []AssignmentView
	if err := q.Order("mg.name asc, cma.model_name asc, cma.channel_id asc").Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ── 旧分组清单迁移（一次性）─────────────────────────────────────
// 旧世界的"可用组"是一份分不清用户组还是模型组的清单：库选项 UserUsableGroups（全局清单）
// 加上 group_ratio_setting 里的 GroupSpecialUsableGroup（按用户组的 ± 补丁）。分家后这一维
// 由「模型组」承载，所以这里把老清单整份复制过来：
//
//	· 清单里出现的每个名字 → 确保 model_groups 有一行（缺才建，不覆盖已有行）
//	· 每个用户组 → 把它在老清单里的可用集整份写成「用户组 × 模型组」分配
//
// 只增不减：管理员在界面上删掉多余的行之后不会被回填加回来（用一次性标记封口）。
const modelGroupLegacyBackfillOptionKey = "ModelGroupLegacyBackfillDone"

func BackfillUserGroupModelGroupsFromLegacy(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&ModelGroup{}) || !db.Migrator().HasTable(&UserGroupModelGroup{}) {
		return nil
	}
	done, err := readOptionValue(db, modelGroupLegacyBackfillOptionKey)
	if err != nil {
		return err
	}
	if done != "" {
		return nil
	}

	usable := readOptionStringMap(db, "UserUsableGroups")
	special := readOptionSpecialUsableGroups(db)

	var userGroups []string
	if db.Migrator().HasTable(&User{}) {
		if err := db.Model(&User{}).Distinct().Pluck("group", &userGroups).Error; err != nil {
			return err
		}
	}

	// 老清单里出现过的名字 + 真实用户组：都按「模型组」建出来（分不清，就两边都建一份）
	wanted := map[string]bool{}
	for name := range usable {
		if n := strings.TrimSpace(name); n != "" {
			wanted[n] = true
		}
	}
	for _, patch := range special {
		for raw := range patch {
			if n := usablePatchGroupName(raw); n != "" {
				wanted[n] = true
			}
		}
	}
	for _, raw := range userGroups {
		if n := strings.TrimSpace(raw); n != "" {
			wanted[n] = true
		}
	}
	if len(wanted) == 0 {
		return markModelGroupLegacyBackfillDone(db)
	}

	existing := map[string]int{}
	var rows []ModelGroup
	if err := db.Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		existing[r.Name] = r.Id
	}
	missing := make([]string, 0, len(wanted))
	for name := range wanted {
		if _, ok := existing[name]; !ok {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	toCreate := make([]ModelGroup, 0, len(missing))
	for _, name := range missing {
		toCreate = append(toCreate, ModelGroup{Name: name, DisplayName: name, Enabled: true})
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

	seen := map[string]bool{}
	var assigned []UserGroupModelGroup
	if err := db.Find(&assigned).Error; err != nil {
		return err
	}
	for _, r := range assigned {
		seen[fmt.Sprintf("%s\x00%d", r.UserGroup, r.ModelGroupId)] = true
	}
	var newAssigns []UserGroupModelGroup
	for _, raw := range userGroups {
		userGroup := strings.TrimSpace(raw)
		if userGroup == "" {
			continue
		}
		for name := range legacyUsableGroupSet(usable, special[userGroup], userGroup) {
			gid, ok := existing[name]
			if !ok {
				continue
			}
			key := fmt.Sprintf("%s\x00%d", userGroup, gid)
			if seen[key] {
				continue
			}
			seen[key] = true
			newAssigns = append(newAssigns, UserGroupModelGroup{UserGroup: userGroup, ModelGroupId: gid, Enabled: true})
		}
	}
	if len(newAssigns) > 0 {
		if err := db.CreateInBatches(newAssigns, 200).Error; err != nil {
			return err
		}
	}
	common.SysLog(fmt.Sprintf("[model-group] 旧清单回填：模型组 +%d，用户组可用分配 +%d", len(toCreate), len(newAssigns)))
	return markModelGroupLegacyBackfillDone(db)
}

// legacyUsableGroupSet 复刻旧口径：全局清单 + 该用户组的 ± / 直接补丁；
// 用户组自己不在清单里时补上自己（老逻辑就是这么兜的）。
func legacyUsableGroupSet(usable, patch map[string]string, userGroup string) map[string]bool {
	set := make(map[string]bool, len(usable))
	for name := range usable {
		if n := strings.TrimSpace(name); n != "" {
			set[n] = true
		}
	}
	for raw := range patch {
		key := strings.TrimSpace(raw)
		if after, ok := strings.CutPrefix(key, "-:"); ok {
			delete(set, strings.TrimSpace(after))
			continue
		}
		if after, ok := strings.CutPrefix(key, "+:"); ok {
			key = strings.TrimSpace(after)
		}
		if key != "" {
			set[key] = true
		}
	}
	if n := strings.TrimSpace(userGroup); n != "" && !set[n] {
		set[n] = true
	}
	return set
}

// usablePatchGroupName 取「额外可见」补丁项里的组名（去掉 ± 前缀）。
func usablePatchGroupName(raw string) string {
	key := strings.TrimSpace(raw)
	if after, ok := strings.CutPrefix(key, "-:"); ok {
		return strings.TrimSpace(after)
	}
	if after, ok := strings.CutPrefix(key, "+:"); ok {
		return strings.TrimSpace(after)
	}
	return key
}

func markModelGroupLegacyBackfillDone(db *gorm.DB) error {
	return writeOptionValue(db, modelGroupLegacyBackfillOptionKey, strconv.FormatInt(time.Now().Unix(), 10))
}

// readOptionValue 直读 options 表（迁移发生在启动早期，内存里的库选项还没加载）。
func readOptionValue(db *gorm.DB, key string) (string, error) {
	if db == nil || !db.Migrator().HasTable(&Option{}) {
		return "", nil
	}
	var row Option
	if err := db.Where(map[string]any{"key": key}).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return row.Value, nil
}

func readOptionStringMap(db *gorm.DB, key string) map[string]string {
	raw, err := readOptionValue(db, key)
	if err != nil || raw == "" {
		return map[string]string{}
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		common.SysLog("[model-group] 库选项解析失败：" + key)
		return map[string]string{}
	}
	return out
}

// readOptionSpecialUsableGroups 读旧的「额外可见」补丁。它可能被拆成
// group_ratio_setting.group_special_usable_group 单键，也可能整体存在 group_ratio_setting 里。
func readOptionSpecialUsableGroups(db *gorm.DB) map[string]map[string]string {
	if raw, err := readOptionValue(db, "group_ratio_setting.group_special_usable_group"); err == nil && raw != "" {
		out := map[string]map[string]string{}
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			return out
		}
	}
	raw, err := readOptionValue(db, "group_ratio_setting")
	if err != nil || raw == "" {
		return map[string]map[string]string{}
	}
	var wrapped struct {
		GroupSpecialUsableGroup map[string]map[string]string `json:"group_special_usable_group"`
	}
	if err := json.Unmarshal([]byte(raw), &wrapped); err != nil {
		return map[string]map[string]string{}
	}
	return wrapped.GroupSpecialUsableGroup
}

func writeOptionValue(db *gorm.DB, key, value string) error {
	if db == nil || !db.Migrator().HasTable(&Option{}) {
		return nil
	}
	var row Option
	err := db.Where(map[string]any{"key": key}).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Create(&Option{Key: key, Value: value}).Error
	}
	if err != nil {
		return err
	}
	row.Value = value
	return db.Save(&row).Error
}

// ReplaceUserGroupModelGroups 把某用户组的可用模型组整份设成 names（缺的模型组一并建出来），
// 不在名单里的老分配一并删掉 —— 对应界面上「组可用」的一次保存。
func ReplaceUserGroupModelGroups(userGroup string, names ...string) error {
	userGroup = strings.TrimSpace(userGroup)
	if DB == nil || userGroup == "" {
		return nil
	}
	if !DB.Migrator().HasTable(&ModelGroup{}) || !DB.Migrator().HasTable(&UserGroupModelGroup{}) {
		if err := ensureModelGroupTables(DB); err != nil {
			return err
		}
	}
	existing := map[string]int{}
	var groups []ModelGroup
	if err := DB.Find(&groups).Error; err != nil {
		return err
	}
	for _, g := range groups {
		existing[g.Name] = g.Id
	}
	var toCreate []ModelGroup
	for _, raw := range names {
		n := strings.TrimSpace(raw)
		if n == "" {
			continue
		}
		if _, ok := existing[n]; !ok {
			toCreate = append(toCreate, ModelGroup{Name: n, DisplayName: n, Enabled: true})
		}
	}
	if len(toCreate) > 0 {
		if err := DB.CreateInBatches(toCreate, 100).Error; err != nil {
			return err
		}
		if err := DB.Find(&groups).Error; err != nil {
			return err
		}
		existing = map[string]int{}
		for _, g := range groups {
			existing[g.Name] = g.Id
		}
	}
	target := map[int]bool{}
	for _, raw := range names {
		if id, ok := existing[strings.TrimSpace(raw)]; ok {
			target[id] = true
		}
	}
	var rows []UserGroupModelGroup
	if err := DB.Where("user_group = ?", userGroup).Find(&rows).Error; err != nil {
		return err
	}
	current := map[int]bool{}
	var stale []int
	for _, r := range rows {
		if target[r.ModelGroupId] {
			current[r.ModelGroupId] = true
			continue
		}
		stale = append(stale, r.Id)
	}
	if len(stale) > 0 {
		if err := DB.Where("id IN ?", stale).Delete(&UserGroupModelGroup{}).Error; err != nil {
			return err
		}
	}
	var toAssign []UserGroupModelGroup
	for id := range target {
		if !current[id] {
			toAssign = append(toAssign, UserGroupModelGroup{UserGroup: userGroup, ModelGroupId: id, Enabled: true})
		}
	}
	sort.Slice(toAssign, func(i, j int) bool { return toAssign[i].ModelGroupId < toAssign[j].ModelGroupId })
	if len(toAssign) == 0 {
		return nil
	}
	return DB.CreateInBatches(toAssign, 200).Error
}

// ListUserGroups 返回用户组清单（身份维度）：真实用户在用的组 ∪ 已有可用分配的组。
// 与模型组是两个独立名字空间 —— 候选里不许混进模型组。
func ListUserGroups() ([]string, error) {
	if DB == nil {
		return nil, nil
	}
	set := map[string]bool{}
	if DB.Migrator().HasTable(&User{}) {
		var groups []string
		if err := DB.Model(&User{}).Distinct().Pluck("group", &groups).Error; err != nil {
			return nil, err
		}
		for _, g := range groups {
			if n := strings.TrimSpace(g); n != "" {
				set[n] = true
			}
		}
	}
	if DB.Migrator().HasTable(&UserGroupModelGroup{}) {
		var rows []UserGroupModelGroup
		if err := DB.Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if n := strings.TrimSpace(r.UserGroup); n != "" {
				set[n] = true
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
