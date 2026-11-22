// @muw-owned
// 通知相关的用户侧聚合统计：管理员要看「这条通道开了几个人、是哪些人」。
//
// 口径统一走 dto.UserSetting 的解析函数，避免页面计数与实际投递出现两套算法。
package service

import (
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/notification_setting"
)

// NotifyChannelUser 是「某条通道的用户名单」里的一行。
type NotifyChannelUser struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Role        int    `json:"role"`
	// Configured 表示这条通道对该用户是否真的可用（邮件有地址、推送有 URL）
	Configured bool `json:"configured"`
}

// NotifyChannelStat 是一条通道的覆盖情况。
type NotifyChannelStat struct {
	Enabled    int `json:"enabled"`    // 用户侧启用了这条通道
	Configured int `json:"configured"` // 其中真正配好了收件地址的
}

func loadNotifyUsers() []model.User {
	var users []model.User
	if err := model.DB.
		Select("id", "username", "display_name", "email", "notify_email", "role", "setting").
		Where("status = ?", common.UserStatusEnabled).
		Order("id").
		Find(&users).Error; err != nil {
		common.SysLog(common.LogText("failed to load users for notification stats: %s", err.Error()))
		return nil
	}
	return users
}

// channelConfigured 报告某条通道对某个用户是否可用。
func channelConfigured(channel string, user model.User, setting dto.UserSetting) bool {
	switch channel {
	case dto.NotifyTypeEmail:
		return strings.TrimSpace(setting.NotificationEmail) != "" || strings.TrimSpace(user.NotificationEmail()) != ""
	case dto.NotifyTypeWebhook:
		return strings.TrimSpace(setting.WebhookUrl) != ""
	case dto.NotifyTypeBark:
		return strings.TrimSpace(setting.BarkUrl) != ""
	case dto.NotifyTypeGotify:
		return strings.TrimSpace(setting.GotifyUrl) != "" && strings.TrimSpace(setting.GotifyToken) != ""
	case dto.NotifyTypeWeb:
		return true // 站内消息零配置
	default:
		return false
	}
}

// NotificationChannelStats 统计每条通道的启用人数与可用人数（站点总闸打开时才有意义）。
func NotificationChannelStats() map[string]NotifyChannelStat {
	stats := make(map[string]NotifyChannelStat, len(notification_setting.Channels()))
	for _, ch := range notification_setting.Channels() {
		stats[ch.Key] = NotifyChannelStat{}
	}
	for _, user := range loadNotifyUsers() {
		setting := user.GetSetting()
		enabled := make(map[string]bool)
		for _, channel := range setting.EffectiveNotifyTypes() {
			enabled[channel] = true
		}
		for channel := range enabled {
			stat := stats[channel]
			stat.Enabled++
			if channelConfigured(channel, user, setting) {
				stat.Configured++
			}
			stats[channel] = stat
		}
	}
	return stats
}

// NotificationMatrixStats 统计「类型 × 通道」实际会投递到的人次，用于矩阵表格的热力。
func NotificationMatrixStats() map[string]map[string]int {
	out := make(map[string]map[string]int, len(notification_setting.Catalog()))
	counts := make(map[string]map[string]int)
	for _, user := range loadNotifyUsers() {
		setting := user.GetSetting()
		for _, descriptor := range notification_setting.Catalog() {
			if descriptor.Audience == notification_setting.AudienceAdmin && user.Role < common.RoleAdminUser {
				continue
			}
			channels := setting.EffectiveChannels(descriptor.Type)
			for _, channel := range channels {
				if !notification_setting.ChannelEnabled(channel) {
					continue
				}
				if counts[descriptor.Type] == nil {
					counts[descriptor.Type] = map[string]int{}
				}
				counts[descriptor.Type][channel]++
			}
		}
	}
	for _, descriptor := range notification_setting.Catalog() {
		row := counts[descriptor.Type]
		if row == nil {
			row = map[string]int{}
		}
		out[descriptor.Type] = row
	}
	return out
}

// NotificationChannelUsers 返回某条通道的用户名单（可按用户名/邮箱/备注搜索，分页）。
// scope=site 表示只按通道总闸算，不看具体类型。
func NotificationChannelUsers(channel string, keyword string, page int, size int) (int, []NotifyChannelUser) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	matched := make([]NotifyChannelUser, 0, 64)
	for _, user := range loadNotifyUsers() {
		setting := user.GetSetting()
		enabled := false
		for _, candidate := range setting.EffectiveNotifyTypes() {
			if candidate == channel {
				enabled = true
				break
			}
		}
		if !enabled {
			continue
		}
		if keyword != "" {
			haystack := strings.ToLower(user.Username + " " + user.DisplayName + " " + user.Email + " " + user.NotificationEmail() + " " + setting.NotificationEmail)
			if !strings.Contains(haystack, keyword) {
				continue
			}
		}
		matched = append(matched, NotifyChannelUser{
			Id:          user.Id,
			Username:    user.Username,
			DisplayName: user.DisplayName,
			Email:       user.NotificationEmail(),
			Role:        user.Role,
			Configured:  channelConfigured(channel, user, setting),
		})
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].Id < matched[j].Id })
	total := len(matched)
	start := (page - 1) * size
	if start >= total {
		return total, []NotifyChannelUser{}
	}
	end := start + size
	if end > total {
		end = total
	}
	return total, matched[start:end]
}

// UserNotifyProfile 是管理员看单个用户「配了什么」的只读视图。
type UserNotifyProfile struct {
	Id          int                 `json:"id"`
	Username    string              `json:"username"`
	DisplayName string              `json:"display_name"`
	Email       string              `json:"email"`
	NotifyTypes []string            `json:"notify_types"`
	Matrix      map[string][]string `json:"matrix"`
	Channels    []UserNotifyChannel `json:"channels"`
	Effective   map[string][]string `json:"effective"`
	// Titles 是类型的展示名（取自通知目录），前端不必再维护一份类型字典
	Titles         map[string]string `json:"titles"`
	ChannelEnabled *bool             `json:"channel_notify_enabled,omitempty"`
}

// UserNotifyChannel 是某条通道在该用户身上的状态。
type UserNotifyChannel struct {
	Key         string `json:"key"`
	Enabled     bool   `json:"enabled"`
	Configured  bool   `json:"configured"`
	SiteEnabled bool   `json:"site_enabled"`
	// Detail 是给管理员看的收件地址/推送地址（邮箱本地部分打码）
	Detail string `json:"detail"`
}

// LoadUserNotifyProfile 组装单个用户的通知视图；用户不存在时返回 nil。
func LoadUserNotifyProfile(userId int) *UserNotifyProfile {
	user, err := model.GetUserById(userId, false)
	if err != nil || user == nil {
		return nil
	}
	setting := user.GetSetting()
	profile := &UserNotifyProfile{
		Id:          user.Id,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Email:       user.NotificationEmail(),
		NotifyTypes: setting.EffectiveNotifyTypes(),
		Matrix:      setting.NotifyMatrix,
		Effective:   map[string][]string{},
		Titles:      map[string]string{},
	}
	if profile.Matrix == nil {
		profile.Matrix = map[string][]string{}
	}
	enabled := make(map[string]bool)
	for _, channel := range profile.NotifyTypes {
		enabled[channel] = true
	}
	for _, ch := range notification_setting.Channels() {
		profile.Channels = append(profile.Channels, UserNotifyChannel{
			Key:         ch.Key,
			Enabled:     enabled[ch.Key],
			Configured:  channelConfigured(ch.Key, *user, setting),
			SiteEnabled: notification_setting.ChannelEnabled(ch.Key),
			Detail:      channelDetail(ch.Key, *user, setting),
		})
	}
	for _, descriptor := range notification_setting.Catalog() {
		if descriptor.Audience == notification_setting.AudienceAdmin && user.Role < common.RoleAdminUser {
			continue
		}
		profile.Effective[descriptor.Type] = setting.EffectiveChannels(descriptor.Type)
		profile.Titles[descriptor.Type] = descriptor.Title
	}
	if user.Role >= common.RoleAdminUser {
		profile.ChannelEnabled = setting.ChannelNotifyEnabled
	}
	return profile
}

func channelDetail(channel string, user model.User, setting dto.UserSetting) string {
	switch channel {
	case dto.NotifyTypeEmail:
		addr := strings.TrimSpace(setting.NotificationEmail)
		if addr == "" {
			addr = strings.TrimSpace(user.NotificationEmail())
		}
		return maskNotifyEmail(addr)
	case dto.NotifyTypeWebhook:
		return maskNotifyURL(setting.WebhookUrl)
	case dto.NotifyTypeBark:
		return maskNotifyURL(setting.BarkUrl)
	case dto.NotifyTypeGotify:
		return maskNotifyURL(setting.GotifyUrl)
	case dto.NotifyTypeWeb:
		return "网页「消息」窗口"
	default:
		return ""
	}
}

// maskNotifyEmail 保留域名与首字符，其余打码：管理员要判断「配没配、是不是这个域名」。
func maskNotifyEmail(addr string) string {
	addr = strings.TrimSpace(addr)
	at := strings.LastIndex(addr, "@")
	if at <= 0 {
		return addr
	}
	local, domain := addr[:at], addr[at+1:]
	if len(local) <= 2 {
		return string(local[:1]) + "***@" + domain
	}
	return local[:2] + "***@" + domain
}

// maskNotifyURL 只留协议与主机，路径/密钥打码。
func maskNotifyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	scheme := ""
	if idx := strings.Index(raw, "://"); idx > 0 {
		scheme = raw[:idx+3]
		raw = raw[idx+3:]
	}
	host := raw
	if idx := strings.IndexAny(raw, "/?"); idx >= 0 {
		host = raw[:idx]
	}
	return scheme + host + "/***"
}
