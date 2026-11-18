// @muw-owned
package model

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/notification_setting"
)

// UserNotification 站内消息（）：只服务网页端的「消息」窗口。
//
// 与站外推送（email / webhook / bark / gotify）同属「通知方式」：用户在个人设置里勾了才
// 落库（见 service.NotifyUser）。运维告警是唯一例外——service.NotifyAdmins 会给管理员
// 强制带上站内通道，免得「邮箱没配、推送没开」时这类消息谁也看不见。
type UserNotification struct {
	Id     int    `json:"id" gorm:"primaryKey"`
	UserId int    `json:"user_id" gorm:"index:idx_user_notification_owner,priority:1"`
	Type   string `json:"type" gorm:"size:64;index"` // 复用 dto.NotifyType*（channel_update 等）
	Title  string `json:"title" gorm:"size:255"`
	// 正文是纯文本台账（上游巡检摘要带换行），前端按 pre-wrap 渲染，不塞 HTML
	Content   string `json:"content" gorm:"type:text"`
	CreatedAt int64  `json:"created_at" gorm:"index:idx_user_notification_owner,priority:2"`
	// 0 = 未读；存读取时刻而不是布尔，方便以后做「何时读的」
	ReadAt int64 `json:"read_at"`
}

func (UserNotification) TableName() string {
	return "user_notifications"
}

// UserNotificationTypeStats 某一类站内消息的实际发送情况（通知设置页展示用）。
type UserNotificationTypeStats struct {
	Total  int64 `json:"total"`
	Unread int64 `json:"unread"`
	LastAt int64 `json:"last_at"`
}

// CountUserNotificationsByType 按通知类型聚合全站站内消息。
// 只反映是否真的投递过；邮件/Webhook 的成败只落在服务日志里，这里统计不到。
func CountUserNotificationsByType() map[string]UserNotificationTypeStats {
	out := map[string]UserNotificationTypeStats{}
	rows := make([]struct {
		Type   string
		Total  int64
		Unread int64
		LastAt int64
	}, 0, 8)
	if err := DB.Model(&UserNotification{}).
		Select("type, COUNT(*) AS total, SUM(CASE WHEN read_at = 0 THEN 1 ELSE 0 END) AS unread, MAX(created_at) AS last_at").
		Group("type").
		Scan(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		key := notification_setting.Category(row.Type)
		stats := out[key]
		stats.Total += row.Total
		stats.Unread += row.Unread
		if row.LastAt > stats.LastAt {
			stats.LastAt = row.LastAt
		}
		out[key] = stats
	}
	return out
}

// foldNotificationCounts 把历史动态类型按分类合并，避免消息窗口里冒出 channel_update_12_3 这样的分栏。
func foldNotificationCounts(rows []UserNotificationTypeCount) []UserNotificationTypeCount {
	if len(rows) == 0 {
		return rows
	}
	index := map[string]int{}
	out := make([]UserNotificationTypeCount, 0, len(rows))
	for _, row := range rows {
		key := notification_setting.Category(row.Type)
		if i, ok := index[key]; ok {
			out[i].Total += row.Total
			out[i].Unread += row.Unread
			continue
		}
		index[key] = len(out)
		row.Type = key
		out = append(out, row)
	}
	return out
}

// CreateUserNotification 落一条站内消息。
func CreateUserNotification(userId int, notifyType string, title string, content string) error {
	if userId <= 0 {
		return errors.New("invalid user id")
	}
	notification := &UserNotification{
		UserId:    userId,
		Type:      notifyType,
		Title:     title,
		Content:   content,
		CreatedAt: common.GetTimestamp(),
	}
	return DB.Create(notification).Error
}

// UserNotificationTypeCount 某一类消息的条数与未读数（消息窗口按类型分栏用）。
type UserNotificationTypeCount struct {
	Type   string `json:"type"`
	Total  int64  `json:"total"`
	Unread int64  `json:"unread"`
}

// UserNotificationPage 列表 + 未读数一次返回：消息窗口同时要两者，别让前端发两个请求。
type UserNotificationPage struct {
	Items  []UserNotification `json:"items"`
	Total  int64              `json:"total"`
	Unread int64              `json:"unread"`
	// Counts 各类型分项统计（不受当前 type 过滤影响，前端据此渲染分栏角标）
	Counts   []UserNotificationTypeCount `json:"counts"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"page_size"`
}

// notifyType 为空表示不过滤；否则只返回该类型（与 unread/counts 无关 —— 那两个始终是全量口径）。
func GetUserNotifications(userId int, page int, pageSize int, unreadOnly bool, notifyType string) (*UserNotificationPage, error) {
	if userId <= 0 {
		return nil, errors.New("invalid user id")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	var total int64
	if err := DB.Model(&UserNotification{}).Where("user_id = ?", userId).Count(&total).Error; err != nil {
		return nil, err
	}

	// 未读数始终是「全部未读」，不受 unread_only 影响 —— 角标要的是这个数
	var unread int64
	if err := DB.Model(&UserNotification{}).
		Where("user_id = ? AND read_at = 0", userId).
		Count(&unread).Error; err != nil {
		return nil, err
	}

	// 分栏角标：每类条数与未读（CASE WHEN 兼容 MySQL / SQLite）
	rows := make([]UserNotificationTypeCount, 0, 4)
	if err := DB.Model(&UserNotification{}).
		Select("type, COUNT(*) AS total, SUM(CASE WHEN read_at = 0 THEN 1 ELSE 0 END) AS unread").
		Where("user_id = ?", userId).
		Group("type").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	rows = foldNotificationCounts(rows)

	query := DB.Model(&UserNotification{}).Where("user_id = ?", userId)
	if notifyType != "" {
		// 分栏可以是多类型组合（前端把同类事件归成一栏），逗号分隔按 IN 查询。
		parts := make([]string, 0, 4)
		for _, raw := range strings.Split(notifyType, ",") {
			if part := strings.TrimSpace(raw); part != "" {
				parts = append(parts, part)
			}
		}
		if len(parts) > 1 {
			query = query.Where("type IN ?", parts)
		} else {
			baseType := notification_setting.Category(notifyType)
			if baseType != notifyType {
				query = query.Where("type = ?", notifyType)
			} else {
				// 历史数据把渠道 ID / 状态拼进了类型（channel_update_12_3），一并算进这一栏
				query = query.Where("type = ? OR type LIKE ?", baseType, baseType+"_%")
			}
		}
	}
	if unreadOnly {
		query = query.Where("read_at = 0")
	}
	items := make([]UserNotification, 0, pageSize)
	if err := query.
		Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &UserNotificationPage{
		Items:    items,
		Total:    total,
		Unread:   unread,
		Counts:   rows,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// MarkUserNotificationsRead 把指定消息标记为已读。userId 进 WHERE：
// 别人的消息 id 传进来也改不到（不额外查一次归属）。
func MarkUserNotificationsRead(userId int, ids []int) (int64, error) {
	if userId <= 0 || len(ids) == 0 {
		return 0, nil
	}
	result := DB.Model(&UserNotification{}).
		Where("user_id = ? AND id IN ? AND read_at = 0", userId, ids).
		Update("read_at", common.GetTimestamp())
	return result.RowsAffected, result.Error
}

func MarkAllUserNotificationsRead(userId int) (int64, error) {
	if userId <= 0 {
		return 0, nil
	}
	result := DB.Model(&UserNotification{}).
		Where("user_id = ? AND read_at = 0", userId).
		Update("read_at", common.GetTimestamp())
	return result.RowsAffected, result.Error
}

// DeleteUserNotifications 删除指定消息（单条/多条共用）。userId 进 WHERE：
// 别人的消息 id 传进来也删不到（与 MarkUserNotificationsRead 同一模式）。
func DeleteUserNotifications(userId int, ids []int) (int64, error) {
	if userId <= 0 || len(ids) == 0 {
		return 0, nil
	}
	result := DB.Where("user_id = ? AND id IN ?", userId, ids).Delete(&UserNotification{})
	return result.RowsAffected, result.Error
}

// DeleteUserNotificationsByScope 按范围清空自己的消息：onlyRead=true 清空已读，
// false 清空全部。同样只作用于 user_id 匹配的行。
func DeleteUserNotificationsByScope(userId int, onlyRead bool) (int64, error) {
	if userId <= 0 {
		return 0, nil
	}
	query := DB.Where("user_id = ?", userId)
	if onlyRead {
		query = query.Where("read_at > 0")
	}
	result := query.Delete(&UserNotification{})
	return result.RowsAffected, result.Error
}
