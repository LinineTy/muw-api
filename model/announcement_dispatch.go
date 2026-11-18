// @muw-owned
package model

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// AnnouncementDispatch 记录某条公告是否已经群发过（按内容+发布时间+类型哈希）。
type AnnouncementDispatch struct {
	Hash      string `json:"hash" gorm:"primaryKey;size:32"`
	CreatedAt int64  `json:"created_at" gorm:"bigint"`
}

func (AnnouncementDispatch) TableName() string { return "announcement_dispatches" }

// ReserveAnnouncementDispatch 原子占位：true 表示这条公告还没群发过。
func ReserveAnnouncementDispatch(hash string) (bool, error) {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return false, gorm.ErrInvalidData
	}
	err := DB.Create(&AnnouncementDispatch{Hash: hash, CreatedAt: time.Now().Unix()}).Error
	if err == nil {
		return true, nil
	}
	if isDuplicateKeyError(err) {
		return false, nil
	}
	return false, err
}

// CountAnnouncementDispatches 返回已记录的公告群发数量（首次部署基线判断用）。
func CountAnnouncementDispatches() (int64, error) {
	var count int64
	err := DB.Model(&AnnouncementDispatch{}).Count(&count).Error
	return count, err
}

// ListEnabledUserIds 返回所有启用用户的 id，用于公告群发。
func ListEnabledUserIds() ([]int, error) {
	var ids []int
	err := DB.Model(&User{}).Where("status = ?", 1).Order("id asc").Pluck("id", &ids).Error
	return ids, err
}

// ApiLabelUser 是有专属域前缀的用户，用于母域变更时批量通知。
type ApiLabelUser struct {
	Id       int
	ApiLabel string
}

// ListApiLabelUsers 返回所有配置了专属域前缀的启用用户。
func ListApiLabelUsers() ([]ApiLabelUser, error) {
	var rows []ApiLabelUser
	err := DB.Model(&User{}).
		Select("id", "api_label").
		Where("status = ? AND api_label <> ''", 1).
		Find(&rows).Error
	return rows, err
}
