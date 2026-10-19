// @muw-owned
package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// 渠道是"全局模型池"：某个模型有哪些渠道在服务它，由渠道自己的声明决定。
// 模型组为某个模型挑渠道时，可选项就是这个池（挑中的才为这个组服务）。

// ChannelPoolEntry 全局渠道池里的一条。
type ChannelPoolEntry struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
}

// ModelChannelsView 一个模型这一行的可选项：全局渠道池 + 本组是否已挑中。
type ModelChannelsView struct {
	ModelName string `json:"model_name"`
	// Enabled 这个组还给不给用这个模型（model_group_models.enabled）。
	// 关掉不影响下面的渠道勾选：再打开就回到关之前。
	Enabled  bool                 `json:"enabled"`
	Channels []ModelChannelOption `json:"channels"`
}

// ModelChannelOption 池里的一个渠道 + 该组是否选中。
type ModelChannelOption struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Enabled     bool   `json:"enabled"`
	// Status 渠道状态（1 启用 / 2 手动停用 / 3 自动停用），界面上给停用的打标志。
	Status int `json:"status"`
}

// ModelGroupChannelMatrix 某个模型组的"模型 × 渠道"矩阵：一次拿全，供界面平铺勾选。
// 池 = 该模型的全局渠道池（abilities 里声明服务它的渠道）；选中 = 分配表里该组已挑中的。
func ModelGroupChannelMatrix(modelGroupId int) ([]ModelChannelsView, error) {
	if DB == nil || modelGroupId <= 0 || !DB.Migrator().HasTable(&Ability{}) {
		return nil, nil
	}
	var groups []ModelGroup
	if err := DB.Where("id = ?", modelGroupId).Find(&groups).Error; err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("model group %d not found", modelGroupId)
	}
	var mounts []ModelGroupModel
	if err := DB.Where("model_group_id = ?", modelGroupId).Order("model_name").Find(&mounts).Error; err != nil {
		return nil, err
	}
	views := make([]ModelChannelsView, 0, len(mounts))
	if len(mounts) == 0 {
		return views, nil
	}
	names := make([]string, 0, len(mounts))
	for _, m := range mounts {
		names = append(names, m.ModelName)
	}
	type poolRow struct {
		ModelName     string
		ChannelId     int
		ChannelName   string
		ChannelGroup  string
		ChannelStatus int
	}
	var pool []poolRow
	// 池 = 声明了本组的渠道（channels.group 含本组名），按模型列出。
	// 没声明本组的渠道不许出现在这里 —— 否则"内部组渠道"会被公开组挑走。
	if err := DB.Table("abilities").
		Select("DISTINCT abilities.model AS model_name, abilities.channel_id AS channel_id, "+
			"COALESCE(channels.name, '') AS channel_name, COALESCE(channels.`group`, '') AS channel_group, "+
			"COALESCE(channels.status, 0) AS channel_status").
		Joins("JOIN channels ON channels.id = abilities.channel_id").
		Where("abilities.model IN ?", names).
		Order("abilities.model, abilities.channel_id").
		Scan(&pool).Error; err != nil {
		return nil, err
	}
	// 已挑中的（分配表 + 池里没有、但历史分配里存在的渠道）
	var rows []ChannelModelAssignment
	if DB.Migrator().HasTable(&ChannelModelAssignment{}) {
		if err := DB.Where("model_group_id = ?", modelGroupId).Find(&rows).Error; err != nil {
			return nil, err
		}
	}
	mountEnabled := make(map[string]bool, len(mounts))
	for _, m := range mounts {
		mountEnabled[m.ModelName] = m.Enabled
	}
	groupName := groups[0].Name
	byModel := make(map[string][]ModelChannelOption, len(mounts))
	for _, p := range pool {
		if !channelDeclaresGroup(p.ChannelGroup, groupName) {
			continue
		}
		byModel[p.ModelName] = append(byModel[p.ModelName], ModelChannelOption{
			ChannelId: p.ChannelId, ChannelName: p.ChannelName, Status: p.ChannelStatus,
		})
	}
	channelMeta := make(map[int]struct {
		Name   string
		Group  string
		Status int
	}, len(rows))
	if len(rows) > 0 {
		ids := make([]int, 0, len(rows))
		seenId := map[int]bool{}
		for _, r := range rows {
			if !seenId[r.ChannelId] {
				seenId[r.ChannelId] = true
				ids = append(ids, r.ChannelId)
			}
		}
		var chRows []struct {
			Id     int
			Name   string
			Group  string
			Status int
		}
		if err := DB.Table("channels").Select("id, name, `group`, status").
			Where("id IN ?", ids).Scan(&chRows).Error; err != nil {
			return nil, err
		}
		for _, c := range chRows {
			channelMeta[c.Id] = struct {
				Name   string
				Group  string
				Status int
			}{Name: c.Name, Group: c.Group, Status: c.Status}
		}
	}
	selected := make(map[string]map[int]bool)
	for _, r := range rows {
		if selected[r.ModelName] == nil {
			selected[r.ModelName] = map[int]bool{}
		}
		if r.Enabled {
			selected[r.ModelName][r.ChannelId] = true
		}
	}
	for _, m := range mounts {
		options := byModel[m.ModelName]
		// 挂载了但全局池里没有任何渠道时，这里必须给出空切片而不是 nil：
		// nil 会被 JSON 序列化成 null，前端 row.channels.filter 直接抛错整页崩。
		if options == nil {
			options = make([]ModelChannelOption, 0)
		}
		seen := make(map[int]bool, len(options))
		for i := range options {
			seen[options[i].ChannelId] = true
			options[i].Enabled = selected[m.ModelName][options[i].ChannelId]
		}
		// abilities 缺行但分配行还在（物化视图滞后）：只要渠道真的声明了本组，也要列出来，
		// 否则会出现"勾着但界面上看不见"的黑箱。
		for id := range selected[m.ModelName] {
			if seen[id] {
				continue
			}
			meta, ok := channelMeta[id]
			if !ok || !channelDeclaresGroup(meta.Group, groupName) {
				continue
			}
			options = append(options, ModelChannelOption{
				ChannelId: id, ChannelName: meta.Name, Enabled: true, Status: meta.Status,
			})
		}
		sort.Slice(options, func(i, j int) bool { return options[i].ChannelId < options[j].ChannelId })
		byModel[m.ModelName] = options
		views = append(views, ModelChannelsView{ModelName: m.ModelName, Enabled: mountEnabled[m.ModelName], Channels: options})
	}
	return views, nil
}

// SetModelGroupModelChannels 把"该模型组对该模型可用的渠道"整体设为给定集合：
// 集合内的行建出来并打开，集合外的一律关掉（行保留，便于回勾）；abilities 同步同一件事。
func SetModelGroupModelChannels(modelGroupId int, modelName string, channelIds []int) error {
	if DB == nil || !DB.Migrator().HasTable(&ChannelModelAssignment{}) || modelGroupId <= 0 || modelName == "" {
		return fmt.Errorf("distribution table not ready")
	}
	var group ModelGroup
	if err := DB.First(&group, modelGroupId).Error; err != nil {
		return fmt.Errorf("model group %d not found", modelGroupId)
	}
	want := make(map[int]bool, len(channelIds))
	if len(channelIds) > 0 {
		var chRows []Channel
		if err := DB.Select("id", "`group`").Where("id IN ?", channelIds).Find(&chRows).Error; err != nil {
			return err
		}
		declared := make(map[int]bool, len(chRows))
		for _, c := range chRows {
			if channelDeclaresGroup(c.Group, group.Name) {
				declared[c.Id] = true
			}
		}
		for _, id := range channelIds {
			if id <= 0 {
				continue
			}
			if !declared[id] {
				return fmt.Errorf("渠道 #%d 没有声明模型组 %q，不能为它服务", id, group.Name)
			}
			want[id] = true
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var rows []ChannelModelAssignment
		if err := tx.Where("model_group_id = ? AND model_name = ?", modelGroupId, modelName).Find(&rows).Error; err != nil {
			return err
		}
		existing := make(map[int]bool, len(rows))
		for _, r := range rows {
			existing[r.ChannelId] = true
			enabled := want[r.ChannelId]
			if r.Enabled == enabled {
				continue
			}
			if err := tx.Model(&ChannelModelAssignment{}).Where("id = ?", r.Id).Update("enabled", enabled).Error; err != nil {
				return err
			}
		}
		for id := range want {
			if existing[id] {
				continue
			}
			if err := tx.Create(&ChannelModelAssignment{
				ChannelId: id, ModelGroupId: modelGroupId, ModelName: modelName, Enabled: true,
			}).Error; err != nil {
				return err
			}
		}
		return syncAbilityRowsForModelGroupChannels(tx, group.Name, modelName, want)
	})
}

// syncAbilityRowsForModelGroupChannels abilities 是仍被其它路径读的物化视图，同步同一件事。
func syncAbilityRowsForModelGroupChannels(tx *gorm.DB, groupName, modelName string, want map[int]bool) error {
	if !tx.Migrator().HasTable(&Ability{}) {
		return nil
	}
	var rows []Ability
	if err := tx.Where("`group` = ? AND model = ?", groupName, modelName).Find(&rows).Error; err != nil {
		return err
	}
	// abilities 的语义是"现在是否为这个组服务"：勾了但渠道本身停用的，不能点亮
	//（否则模型广场/模型列表又会把打不了的模型列出来 —— 停用渠道被组页面保存一次就复活过）。
	ids := make([]int, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	channelEnabled := make(map[int]bool, len(ids))
	if len(ids) > 0 {
		var chs []Channel
		if err := tx.Select("id", "status").Where("id IN ?", ids).Find(&chs).Error; err != nil {
			return err
		}
		for _, c := range chs {
			channelEnabled[c.Id] = c.Status == common.ChannelStatusEnabled
		}
	}
	existing := make(map[int]bool, len(rows))
	for _, r := range rows {
		existing[r.ChannelId] = true
		enabled := want[r.ChannelId] && channelEnabled[r.ChannelId]
		if r.Enabled == enabled {
			continue
		}
		if err := tx.Model(&Ability{}).
			Where("channel_id = ? AND `group` = ? AND model = ?", r.ChannelId, groupName, modelName).
			Update("enabled", enabled).Error; err != nil {
			return err
		}
	}
	for id := range want {
		if existing[id] {
			continue
		}
		if err := tx.Create(&Ability{
			Group: groupName, Model: modelName, ChannelId: id, Enabled: channelEnabled[id],
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// channelDeclaresGroup 渠道的 group 字段（逗号分隔）里是否包含该模型组。
// 这是"声明即授权"的判据：没声明的组，渠道不许为它服务。
func channelDeclaresGroup(groupList, group string) bool {
	for _, g := range strings.Split(groupList, ",") {
		if strings.EqualFold(strings.TrimSpace(g), group) {
			return true
		}
	}
	return false
}
