// @muw-owned
package model

import (
	"fmt"
	"sort"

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
		ModelName   string
		ChannelId   int
		ChannelName string
	}
	var pool []poolRow
	if err := DB.Table("abilities").
		Select("DISTINCT abilities.model AS model_name, abilities.channel_id AS channel_id, COALESCE(channels.name, '') AS channel_name").
		Joins("LEFT JOIN channels ON channels.id = abilities.channel_id").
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
	byModel := make(map[string][]ModelChannelOption, len(mounts))
	for _, p := range pool {
		byModel[p.ModelName] = append(byModel[p.ModelName], ModelChannelOption{ChannelId: p.ChannelId, ChannelName: p.ChannelName})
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
		// 池里没有但这组已经挑中的渠道也列出来（渠道改过声明时不留死角）
		for id := range selected[m.ModelName] {
			if seen[id] {
				continue
			}
			options = append(options, ModelChannelOption{ChannelId: id, Enabled: true})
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
	for _, id := range channelIds {
		if id > 0 {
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
	existing := make(map[int]bool, len(rows))
	for _, r := range rows {
		existing[r.ChannelId] = true
		enabled := want[r.ChannelId]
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
			Group: groupName, Model: modelName, ChannelId: id, Enabled: true,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}
