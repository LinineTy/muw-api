// @muw-owned
package model

import (
	"errors"
	"strings"
	"time"
)

// NotifyDelivery 记录一条通知的幂等键：同一 (类型, 幂等键, 用户) 只投递一次。
// 支付回调重放、群发任务重跑都靠它避免重复打扰用户。
type NotifyDelivery struct {
	Id        int    `json:"id" gorm:"primaryKey"`
	Type      string `json:"type" gorm:"size:64;uniqueIndex:idx_notify_delivery_once,priority:1"`
	DedupeKey string `json:"dedupe_key" gorm:"size:128;uniqueIndex:idx_notify_delivery_once,priority:2"`
	UserId    int    `json:"user_id" gorm:"uniqueIndex:idx_notify_delivery_once,priority:3"`
	CreatedAt int64  `json:"created_at" gorm:"bigint;index"`
}

func (NotifyDelivery) TableName() string { return "notify_deliveries" }

// ReserveNotifyDelivery 原子占位：返回 true 表示这件事还没通知过这个用户。
// 唯一索引冲突（并发或重放）返回 false，不算错误。
func ReserveNotifyDelivery(notifyType, dedupeKey string, userId int) (bool, error) {
	notifyType = strings.TrimSpace(notifyType)
	dedupeKey = strings.TrimSpace(dedupeKey)
	if notifyType == "" || dedupeKey == "" || userId <= 0 {
		return false, errors.New("invalid notify delivery key")
	}
	err := DB.Create(&NotifyDelivery{
		Type:      notifyType,
		DedupeKey: dedupeKey,
		UserId:    userId,
		CreatedAt: time.Now().Unix(),
	}).Error
	if err == nil {
		return true, nil
	}
	if isDuplicateKeyError(err) {
		return false, nil
	}
	return false, err
}
