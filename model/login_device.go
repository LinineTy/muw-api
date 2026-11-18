// @muw-owned
package model

import "github.com/QuantumNous/new-api/common"

// UserLoginDevice 记录用户登录过的 (IP, UA) 组合，用于识别「新设备登录」。
// ua_hash 只存摘要，避免把完整 UA 当长期档案存下来。
type UserLoginDevice struct {
	Id        int    `json:"id" gorm:"primaryKey"`
	UserId    int    `json:"user_id" gorm:"uniqueIndex:idx_user_login_device,priority:1"`
	Ip        string `json:"ip" gorm:"size:64;uniqueIndex:idx_user_login_device,priority:2"`
	UaHash    string `json:"ua_hash" gorm:"size:32;uniqueIndex:idx_user_login_device,priority:3"`
	FirstSeen int64  `json:"first_seen" gorm:"bigint;index"`
	LastSeen  int64  `json:"last_seen" gorm:"bigint"`
}

func (UserLoginDevice) TableName() string { return "user_login_devices" }

// RecordLoginDevice 记录一次网页登录。isNew 表示这组 (IP, UA) 此前没出现过，
// others 是该用户已有的其它设备数量（0 表示这是第一次登录，不该提醒）。
func RecordLoginDevice(userId int, ip, uaHash string) (isNew bool, others int64, err error) {
	now := common.GetTimestamp()
	row := UserLoginDevice{UserId: userId, Ip: ip, UaHash: uaHash, FirstSeen: now, LastSeen: now}
	if err := DB.Create(&row).Error; err != nil {
		if !isDuplicateKeyError(err) {
			return false, 0, err
		}
		DB.Model(&UserLoginDevice{}).
			Where("user_id = ? AND ip = ? AND ua_hash = ?", userId, ip, uaHash).
			Update("last_seen", now)
		isNew = false
	} else {
		isNew = true
	}
	var total int64
	if err := DB.Model(&UserLoginDevice{}).Where("user_id = ?", userId).Count(&total).Error; err != nil {
		return isNew, 0, err
	}
	if total <= 0 {
		return isNew, 0, nil
	}
	return isNew, total - 1, nil
}
