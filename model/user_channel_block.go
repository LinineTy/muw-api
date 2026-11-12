// @muw-owned
package model

import (
	"errors"
	"sync"

	"gorm.io/gorm"
)

// ErrUserChannelBlockExists 同一 (用户, 渠道) 只允许一条规则。
var ErrUserChannelBlockExists = errors.New("user channel block already exists")

// UserChannelBlock 用户 × 渠道的永久禁用规则。命中后这条渠道直接从该用户的选路
// 候选里消失：不计数、不返回 429，用户看到的就是"这条渠道不存在"。
// 与 rate_limits 分开存：那边是带窗口的配额，语义不同，混用会让两条判定互相污染。
type UserChannelBlock struct {
	Id        int    `json:"id" gorm:"primaryKey"`
	UserId    int    `json:"user_id" gorm:"index:idx_user_channel_block,unique,priority:1;not null"`
	ChannelId int    `json:"channel_id" gorm:"index:idx_user_channel_block,unique,priority:2;not null"`
	Remark    string `json:"remark" gorm:"type:varchar(255)"`
	CreatedAt int64  `json:"created_at" gorm:"bigint;autoCreateTime"`
}

func (UserChannelBlock) TableName() string {
	return "user_channel_blocks"
}

var (
	userChannelBlockLock  sync.RWMutex
	userChannelBlockCache = map[int][]int{}
)

// EnsureUserChannelBlockTable 幂等建表：存量库走"跳过 AutoMigrate"路径，必须单独补。
func EnsureUserChannelBlockTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&UserChannelBlock{}) {
		return nil
	}
	return db.Migrator().CreateTable(&UserChannelBlock{})
}

// RefreshUserChannelBlockCache 重载「用户 → 被禁用渠道」索引。每次写操作后调用；
// 选路每轮只读缓存，不打库。
func RefreshUserChannelBlockCache() error {
	if DB == nil || !DB.Migrator().HasTable(&UserChannelBlock{}) {
		return nil
	}
	var rows []UserChannelBlock
	if err := DB.Find(&rows).Error; err != nil {
		return err
	}
	next := make(map[int][]int, len(rows))
	for _, row := range rows {
		next[row.UserId] = append(next[row.UserId], row.ChannelId)
	}
	userChannelBlockLock.Lock()
	userChannelBlockCache = next
	userChannelBlockLock.Unlock()
	return nil
}

// BlockedChannelIDsForUser 返回该用户被拿掉的渠道 id（副本，调用方可以随意持有）。
func BlockedChannelIDsForUser(userId int) []int {
	if userId <= 0 {
		return nil
	}
	userChannelBlockLock.RLock()
	defer userChannelBlockLock.RUnlock()
	ids := userChannelBlockCache[userId]
	if len(ids) == 0 {
		return nil
	}
	out := make([]int, len(ids))
	copy(out, ids)
	return out
}

func ListUserChannelBlocks(userId int) ([]UserChannelBlock, error) {
	var rows []UserChannelBlock
	err := DB.Where("user_id = ?", userId).Order("channel_id asc").Find(&rows).Error
	return rows, err
}

// AddUserChannelBlock 写一条规则并刷新缓存；重复规则返回 ErrUserChannelBlockExists。
func AddUserChannelBlock(block *UserChannelBlock) error {
	if block == nil || block.UserId <= 0 || block.ChannelId <= 0 {
		return errors.New("invalid user channel block")
	}
	var existing int64
	if err := DB.Model(&UserChannelBlock{}).
		Where("user_id = ? AND channel_id = ?", block.UserId, block.ChannelId).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return ErrUserChannelBlockExists
	}
	if err := DB.Create(block).Error; err != nil {
		// Count 与 Create 之间可能被并发插入抢先：唯一索引报错同样按"已存在"处理。
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrUserChannelBlockExists
		}
		return err
	}
	return RefreshUserChannelBlockCache()
}

func DeleteUserChannelBlock(userId int, channelId int) error {
	if err := DB.Where("user_id = ? AND channel_id = ?", userId, channelId).
		Delete(&UserChannelBlock{}).Error; err != nil {
		return err
	}
	return RefreshUserChannelBlockCache()
}

// deleteUserChannelBlocksForChannels 渠道被删时清掉指向它的规则（调用方负责刷新缓存）。
func deleteUserChannelBlocksForChannels(tx *gorm.DB, channelIds []int) error {
	if len(channelIds) == 0 {
		return nil
	}
	if !tx.Migrator().HasTable(&UserChannelBlock{}) {
		return nil
	}
	return tx.Where("channel_id in (?)", channelIds).Delete(&UserChannelBlock{}).Error
}

// deleteUserChannelBlocksForUser 删用户时清掉他的规则（调用方负责刷新缓存）。
func deleteUserChannelBlocksForUser(tx *gorm.DB, userId int) error {
	if userId <= 0 || !tx.Migrator().HasTable(&UserChannelBlock{}) {
		return nil
	}
	return tx.Where("user_id = ?", userId).Delete(&UserChannelBlock{}).Error
}

// ChannelBlockUser 渠道视角的禁用名单：谁不能用这条渠道。
type ChannelBlockUser struct {
	UserId      int    `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Remark      string `json:"remark"`
	CreatedAt   int64  `json:"created_at"`
}

// ListChannelBlockUsers 按渠道反查被拿掉它的用户（用户名取自 users，删号后留空）。
func ListChannelBlockUsers(channelId int) ([]ChannelBlockUser, error) {
	rows := make([]ChannelBlockUser, 0)
	err := DB.Table("user_channel_blocks AS b").
		Select("b.user_id, u.username, u.display_name, b.remark, b.created_at").
		Joins("LEFT JOIN users u ON u.id = b.user_id").
		Where("b.channel_id = ?", channelId).
		Order("b.user_id asc").
		Scan(&rows).Error
	return rows, err
}
