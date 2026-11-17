package model

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"

	"gorm.io/gorm"
)

type Redemption struct {
	Id           int            `json:"id"`
	UserId       int            `json:"user_id"`
	Key          string         `json:"key" gorm:"type:char(32);uniqueIndex"`
	Status       int            `json:"status" gorm:"default:1"`
	Name         string         `json:"name" gorm:"index"`
	Quota        int            `json:"quota" gorm:"default:100"`
	Type         int            `json:"type" gorm:"default:1"`     // 用途：1=兑换额度，2=注册邀请（创建后不可改）
	MaxUses      int            `json:"max_uses" gorm:"default:1"` // 可用次数，1 即一次性（创建后不可改）
	UsedCount    int            `json:"used_count" gorm:"default:0"`
	CreatedTime  int64          `json:"created_time" gorm:"bigint"`
	RedeemedTime int64          `json:"redeemed_time" gorm:"bigint"`
	Count        int            `json:"count" gorm:"-:all"` // only for api request
	UsedUserId   int            `json:"used_user_id"`
	DeletedAt    gorm.DeletedAt `gorm:"index"`
	ExpiredTime  int64          `json:"expired_time" gorm:"bigint"` // 过期时间，0 表示不过期

	// IsTrap 钓鱼标记：占用、名额与审计流程与普通邀请码完全一致，唯一区别是命中后的
	// 效果——不激活账号，改为停用账号并写入封禁原因（见 controller.ActivateInviteCode）。
	// 未显式打标的码一律 false。
	IsTrap bool `json:"is_trap" gorm:"column:is_trap;default:false"`

	// AssignedUserId 专属领取人：>0 时只有该用户能在领取页看到并领取，且
	// MaxUses 固定为 1（一份就是一份）。0 表示不限定人。
	AssignedUserId int `json:"assigned_user_id" gorm:"column:assigned_user_id;index;default:0"`
	// Listed 是否上架到用户端领取页（只有额度码可上架）。不上架的码仍是
	// 私下发放的凭证，只能手工输入 key 兑换。
	Listed bool `json:"listed" gorm:"column:listed;default:false"`
	// Remark 领取页展示的备注（Name 只有 20 字，备注给长说明）。
	Remark string `json:"remark" gorm:"type:varchar(200);default:''"`
}

// RedemptionUse 记录每个码被哪些用户使用过。(redemption_id, user_id) 唯一，保证
// 同一用户不能重复兑换同一码，即使码的可用次数（max_uses）尚未用满。used_count
// 仍表示总使用次数，与 redemption_uses 的行数一致。
type RedemptionUse struct {
	Id           int   `json:"id"`
	RedemptionId int   `json:"redemption_id" gorm:"index;uniqueIndex:idx_redemption_use"`
	UserId       int   `json:"user_id" gorm:"index;uniqueIndex:idx_redemption_use"`
	UsedTime     int64 `json:"used_time" gorm:"bigint"`
}

func (RedemptionUse) TableName() string { return "redemption_uses" }

// isDuplicateKeyError 判断是否为唯一约束冲突（跨 SQLite/MySQL/PostgreSQL）。
// 生产 gorm.Config 未开 TranslateError，gorm.ErrDuplicatedKey 不会自动命中，
// 需按各驱动错误文本兜底。
func isDuplicateKeyError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || // SQLite
		strings.Contains(msg, "duplicate entry") || // MySQL
		strings.Contains(msg, "duplicate key") // PostgreSQL
}

func GetAllRedemptions(startIdx int, num int) (redemptions []*Redemption, total int64, err error) {
	// 开始事务
	tx := DB.Begin()
	if tx.Error != nil {
		return nil, 0, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 获取总数
	err = tx.Model(&Redemption{}).Count(&total).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// 获取分页数据
	err = tx.Order("id desc").Limit(num).Offset(startIdx).Find(&redemptions).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// 提交事务
	if err = tx.Commit().Error; err != nil {
		return nil, 0, err
	}

	return redemptions, total, nil
}

func SearchRedemptions(keyword string, status string, startIdx int, num int) (redemptions []*Redemption, total int64, err error) {
	tx := DB.Begin()
	if tx.Error != nil {
		return nil, 0, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	query := tx.Model(&Redemption{})

	if keyword != "" {
		if id, err := strconv.Atoi(keyword); err == nil {
			query = query.Where("id = ? OR name LIKE ?", id, keyword+"%")
		} else {
			query = query.Where("name LIKE ?", keyword+"%")
		}
	}

	if status != "" {
		now := common.GetTimestamp()
		switch status {
		case "expired":
			query = query.Where(
				"status = ? AND expired_time != 0 AND expired_time < ?",
				common.RedemptionCodeStatusEnabled,
				now,
			)
		case strconv.Itoa(common.RedemptionCodeStatusEnabled):
			query = query.Where(
				"status = ? AND (expired_time = 0 OR expired_time >= ?)",
				common.RedemptionCodeStatusEnabled,
				now,
			)
		case strconv.Itoa(common.RedemptionCodeStatusDisabled):
			query = query.Where("status = ?", common.RedemptionCodeStatusDisabled)
		case strconv.Itoa(common.RedemptionCodeStatusUsed):
			query = query.Where("status = ?", common.RedemptionCodeStatusUsed)
		}
	}

	// Get total count
	err = query.Count(&total).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	// Get paginated data
	err = query.Order("id desc").Limit(num).Offset(startIdx).Find(&redemptions).Error
	if err != nil {
		tx.Rollback()
		return nil, 0, err
	}

	if err = tx.Commit().Error; err != nil {
		return nil, 0, err
	}

	return redemptions, total, nil
}

func GetRedemptionById(id int) (*Redemption, error) {
	if id == 0 {
		return nil, errors.New("id 为空！")
	}
	redemption := Redemption{Id: id}
	var err error = nil
	err = DB.First(&redemption, "id = ?", id).Error
	return &redemption, err
}

var (
	ErrRedemptionInvalid      = errors.New("无效的兑换码")
	ErrRedemptionUsed         = errors.New("该兑换码已被使用")
	ErrRedemptionDisabled     = errors.New("该兑换码已被禁用")
	ErrRedemptionExpired      = errors.New("该兑换码已过期")
	ErrRedemptionTypeMismatch = errors.New("该兑换码不可用于兑换额度")
)

func Redeem(key string, userId int) (quota int, err error) {
	if key == "" {
		return 0, ErrRedemptionInvalid
	}
	if userId == 0 {
		return 0, ErrRedeemFailed
	}
	redemption := &Redemption{}

	keyCol := "`key`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		keyCol = `"key"`
	}
	common.RandomSleep()
	err = DB.Transaction(func(tx *gorm.DB) error {
		err := lockForUpdate(tx).Where(keyCol+" = ?", key).First(redemption).Error
		if err != nil {
			return ErrRedemptionInvalid
		}
		if redemption.Status == common.RedemptionCodeStatusDisabled {
			return ErrRedemptionDisabled
		}
		if redemption.Status != common.RedemptionCodeStatusEnabled {
			return ErrRedemptionUsed
		}
		if redemption.Type != common.RedemptionCodeTypeTopup {
			return ErrRedemptionTypeMismatch
		}
		if redemption.ExpiredTime != 0 && redemption.ExpiredTime < common.GetTimestamp() {
			return ErrRedemptionExpired
		}
		// Compare-and-swap on the remaining slots: only the transaction that
		// bumps used_count past max_uses wins the last slot, so a concurrent
		// redeem of the same code loses here even without a row lock (e.g. on
		// SQLite).
		updated, nowFull, err := consumeRedemptionSlot(tx, redemption, userId)
		if err != nil {
			return err
		}
		if !updated {
			return ErrRedemptionUsed
		}
		if nowFull {
			if err := tx.Model(&Redemption{}).
				Where("id = ? AND status = ?", redemption.Id, common.RedemptionCodeStatusEnabled).
				Update("status", common.RedemptionCodeStatusUsed).Error; err != nil {
				return err
			}
		}
		return creditTopUpQuota(tx, userId, redemption.Quota, nil)
	})
	if err != nil {
		common.SysError("redemption failed: " + err.Error())
		switch {
		case errors.Is(err, ErrRedemptionInvalid):
			return 0, ErrRedemptionInvalid
		case errors.Is(err, ErrRedemptionUsed):
			return 0, ErrRedemptionUsed
		case errors.Is(err, ErrRedemptionDisabled):
			return 0, ErrRedemptionDisabled
		case errors.Is(err, ErrRedemptionExpired):
			return 0, ErrRedemptionExpired
		case errors.Is(err, ErrRedemptionTypeMismatch):
			return 0, ErrRedemptionTypeMismatch
		default:
			return 0, ErrRedeemFailed
		}
	}
	syncCreditUserQuotaCache(userId, redemption.Quota, "redemption")
	RecordTopupLogWithPayment(userId, fmt.Sprintf("通过兑换码充值 %s，兑换码ID %d", logger.FormatUserQuota(redemption.Quota), redemption.Id), "redemption")
	return redemption.Quota, nil
}

// consumeRedemptionSlot 原子占用一个可用槽位：CAS 使 used_count 递增（并刷新
// redeemed_time，usedUserId > 0 时记录使用者）。返回 updated（是否占用成功）与
// nowFull（是否已用满）。成功后必须在事务内重新读取 used_count 判满，否则 SQLite
// 下两个事务都可能读到旧值而漏翻 status。
func consumeRedemptionSlot(tx *gorm.DB, redemption *Redemption, usedUserId int) (updated bool, nowFull bool, err error) {
	fields := map[string]interface{}{
		"used_count":    gorm.Expr("used_count + 1"),
		"redeemed_time": common.GetTimestamp(),
	}
	if usedUserId > 0 {
		fields["used_user_id"] = usedUserId
	}
	result := tx.Model(&Redemption{}).
		Where("id = ? AND status = ? AND used_count < max_uses", redemption.Id, common.RedemptionCodeStatusEnabled).
		Updates(fields)
	if result.Error != nil {
		return false, false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, false, nil
	}
	if usedUserId > 0 {
		// 同一用户不能重复兑换同一码：先查存在即静默拒绝（不产生 SQL 冲突日志），
		// 再插入；唯一索引仅在并发下兜底，冲突时本事务（含刚递增的 used_count）回滚。
		var used RedemptionUse
		if err := tx.Where("redemption_id = ? AND user_id = ?", redemption.Id, usedUserId).
			Limit(1).Find(&used).Error; err != nil {
			return false, false, err
		}
		if used.Id != 0 {
			return false, false, nil
		}
		if err := tx.Create(&RedemptionUse{
			RedemptionId: redemption.Id,
			UserId:       usedUserId,
			UsedTime:     common.GetTimestamp(),
		}).Error; err != nil {
			if isDuplicateKeyError(err) {
				return false, false, nil
			}
			return false, false, err
		}
	}
	var usedCount int
	if err := tx.Model(&Redemption{}).Where("id = ?", redemption.Id).Pluck("used_count", &usedCount).Error; err != nil {
		return false, false, err
	}
	return true, usedCount >= redemption.MaxUses, nil
}

var (
	ErrInviteCodeInvalid  = errors.New("无效的邀请码")
	ErrInviteCodeDisabled = errors.New("邀请码已被禁用")
	ErrInviteCodeUsed     = errors.New("邀请码已被使用")
	ErrInviteCodeExpired  = errors.New("邀请码已过期")
)

// OccupyInviteCode 校验并占用一个注册邀请码名额（用途必须为邀请，Type=2）。
// 占用成功返回码 id 与钓鱼标记（IsTrap，见 Redemption.IsTrap）；注册流程后续
// 创建用户失败时调用 ReleaseInviteCode 回滚。钓鱼码的占用、名额与审计与普通
// 邀请码完全一致，区别只在调用方命中后如何处理（正常激活 / 停用账号）。
// 注意：占位时不写 used_user_id（注册用户的 id 此时未知），由调用方在用户创建
// 成功后调用 MarkInviteCodeUsed 回填。
func OccupyInviteCode(key string) (codeId int, isTrap bool, err error) {
	if key == "" {
		return 0, false, ErrInviteCodeInvalid
	}
	redemption := &Redemption{}

	keyCol := "`key`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		keyCol = `"key"`
	}
	common.RandomSleep()
	err = DB.Transaction(func(tx *gorm.DB) error {
		err := lockForUpdate(tx).Where(keyCol+" = ?", key).First(redemption).Error
		if err != nil {
			return ErrInviteCodeInvalid
		}
		if redemption.Type != common.RedemptionCodeTypeInvite {
			// 类型不符（这是兑换码而非邀请码）优先级最高：无论其状态如何都报"无效的邀请码"。
			return ErrInviteCodeInvalid
		}
		if redemption.Status == common.RedemptionCodeStatusDisabled {
			return ErrInviteCodeDisabled
		}
		if redemption.Status != common.RedemptionCodeStatusEnabled {
			return ErrInviteCodeUsed
		}
		if redemption.ExpiredTime != 0 && redemption.ExpiredTime < common.GetTimestamp() {
			return ErrInviteCodeExpired
		}
		updated, nowFull, err := consumeRedemptionSlot(tx, redemption, 0)
		if err != nil {
			return err
		}
		if !updated {
			return ErrInviteCodeUsed
		}
		if nowFull {
			return tx.Model(&Redemption{}).
				Where("id = ? AND status = ?", redemption.Id, common.RedemptionCodeStatusEnabled).
				Update("status", common.RedemptionCodeStatusUsed).Error
		}
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return redemption.Id, redemption.IsTrap, nil
}

// ReleaseInviteCode 回滚一次邀请码占用（注册失败时调用），并把因本次占用占满而
// 翻为已用的码恢复为可注册状态。条件更新天然处理并发下其他占位导致的边界。
func ReleaseInviteCode(codeId int) error {
	if codeId == 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&Redemption{}).
			Where("id = ? AND used_count > 0", codeId).
			Update("used_count", gorm.Expr("used_count - 1"))
		if result.Error != nil {
			return result.Error
		}
		return tx.Model(&Redemption{}).
			Where("id = ? AND status = ? AND used_count < max_uses", codeId, common.RedemptionCodeStatusUsed).
			Update("status", common.RedemptionCodeStatusEnabled).Error
	})
}

// MarkInviteCodeUsed 记录最后一位使用该邀请码注册成功的用户 id，并登记该用户对
// 该码的使用（redemption_uses），保持与兑换码一致的"每用户一次"语义。
func MarkInviteCodeUsed(codeId, userId int) error {
	if codeId == 0 || userId == 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&RedemptionUse{
			RedemptionId: codeId,
			UserId:       userId,
			UsedTime:     common.GetTimestamp(),
		}).Error; err != nil {
			return err
		}
		return tx.Model(&Redemption{}).Where("id = ?", codeId).Update("used_user_id", userId).Error
	})
}

// guardQuotaForWrite 充值码必须携带正额度；注册邀请码是纯门禁、不携带额度
// （controller 侧已把 quota 归零），不能套用充值码的校验——否则后台既建不出
// 邀请码（AddRedemption 归零后 Insert 报错），也改不了（Update 同样报错）。
func (redemption *Redemption) guardQuotaForWrite() error {
	if redemption.Type == common.RedemptionCodeTypeInvite {
		redemption.Quota = 0
		return nil
	}
	if redemption.Quota <= 0 {
		return errors.New("redemption quota must be positive")
	}
	return common.ValidateWalletQuota(redemption.Quota)
}

func (redemption *Redemption) Insert() error {
	if err := redemption.guardQuotaForWrite(); err != nil {
		return err
	}
	if err := DB.Create(redemption).Error; err != nil {
		return err
	}
	if redemption.Type == common.RedemptionCodeTypeInvite && redemption.Quota != 0 {
		// quota 列带 default:100，插入零值会被数据库默认值覆盖（GORM 的 Select("*")
		// 也绕不过 default 标签），显式回写成 0，保证邀请码"不携带额度"在库里也成立。
		if err := DB.Model(redemption).Update("quota", 0).Error; err != nil {
			return err
		}
		redemption.Quota = 0
	}
	return nil
}

func (redemption *Redemption) SelectUpdate() error {
	// This can update zero values
	return DB.Model(redemption).Select("redeemed_time", "status").Updates(redemption).Error
}

// Update Make sure your token's fields is completed, because this will update non-zero values
func (redemption *Redemption) Update() error {
	if err := redemption.guardQuotaForWrite(); err != nil {
		return err
	}
	var err error
	err = DB.Model(redemption).Select("name", "status", "quota", "redeemed_time", "expired_time", "is_trap",
		"assigned_user_id", "listed", "remark").Updates(redemption).Error
	return err
}

func (redemption *Redemption) Delete() error {
	var err error
	err = DB.Delete(redemption).Error
	return err
}

func DeleteRedemptionById(id int) (err error) {
	if id == 0 {
		return errors.New("id 为空！")
	}
	redemption := Redemption{Id: id}
	err = DB.Where(redemption).First(&redemption).Error
	if err != nil {
		return err
	}
	return redemption.Delete()
}

func DeleteInvalidRedemptions() (int64, error) {
	now := common.GetTimestamp()
	result := DB.Where("status IN ? OR (status = ? AND expired_time != 0 AND expired_time < ?)", []int{common.RedemptionCodeStatusUsed, common.RedemptionCodeStatusDisabled}, common.RedemptionCodeStatusEnabled, now).Delete(&Redemption{})
	return result.RowsAffected, result.Error
}

// ClaimableRedemption 用户端「可领取」视图：不返回 key，领取按 id 走。
type ClaimableRedemption struct {
	Id          int    `json:"id"`
	Name        string `json:"name"`
	Remark      string `json:"remark"`
	Quota       int    `json:"quota"`
	Remaining   int    `json:"remaining"`
	ExpiredTime int64  `json:"expired_time"`
	Exclusive   bool   `json:"exclusive"`
}

// ClaimableRedemptions 列出用户能领的码：点名给他的专属码 + 已上架陈列的公开码。
// 已领过、已用满、已停用、已过期的一律不返回。
func ClaimableRedemptions(userId int) ([]ClaimableRedemption, error) {
	if userId <= 0 {
		return nil, nil
	}
	now := common.GetTimestamp()
	var rows []Redemption
	err := DB.Where("type = ? AND status = ?", common.RedemptionCodeTypeTopup, common.RedemptionCodeStatusEnabled).
		Where("used_count < max_uses").
		Where("expired_time = 0 OR expired_time > ?", now).
		Where("assigned_user_id = ? OR (listed = ? AND assigned_user_id = 0)", userId, true).
		Order("assigned_user_id desc, id asc").Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Id)
	}
	var usedIds []int
	if err := DB.Model(&RedemptionUse{}).Where("user_id = ? AND redemption_id IN ?", userId, ids).
		Pluck("redemption_id", &usedIds).Error; err != nil {
		return nil, err
	}
	used := make(map[int]bool, len(usedIds))
	for _, id := range usedIds {
		used[id] = true
	}
	out := make([]ClaimableRedemption, 0, len(rows))
	for _, row := range rows {
		if used[row.Id] {
			continue
		}
		out = append(out, ClaimableRedemption{
			Id:          row.Id,
			Name:        row.Name,
			Remark:      row.Remark,
			Quota:       row.Quota,
			Remaining:   row.MaxUses - row.UsedCount,
			ExpiredTime: row.ExpiredTime,
			Exclusive:   row.AssignedUserId > 0,
		})
	}
	return out, nil
}

// RedeemById 按 id 领取：先确认这个码确实是"这个人能领的"（专属码属于他，
// 或公开码已上架陈列），再交给 Redeem 走同一套核销（行锁 + 槽位 CAS +
// 每用户唯一），保证领取页与手工输码不会重复发放。
func RedeemById(id, userId int) (int, error) {
	if id <= 0 || userId <= 0 {
		return 0, ErrRedemptionInvalid
	}
	var code Redemption
	if err := DB.Select("id", "key", "assigned_user_id", "listed", "type").First(&code, id).Error; err != nil {
		return 0, ErrRedemptionInvalid
	}
	if code.Type != common.RedemptionCodeTypeTopup {
		return 0, ErrRedemptionTypeMismatch
	}
	if code.AssignedUserId != 0 && code.AssignedUserId != userId {
		return 0, ErrRedemptionInvalid
	}
	if code.AssignedUserId == 0 && !code.Listed {
		return 0, ErrRedemptionInvalid
	}
	return Redeem(code.Key, userId)
}

// BatchDeleteRedemptions soft-deletes the selected codes in one statement.
func BatchDeleteRedemptions(ids []int) (int64, error) {
	if len(ids) == 0 || len(ids) > 1000 {
		return 0, errors.New("select between 1 and 1000 redemption codes")
	}
	for _, id := range ids {
		if id <= 0 {
			return 0, errors.New("redemption IDs must be positive")
		}
	}
	result := DB.Where("id IN ?", ids).Delete(&Redemption{})
	return result.RowsAffected, result.Error
}

// GetRedemptionsByKeys 取刚创建的那批行。管理端拿它就地插入列表，
// 不必再等一次全量刷新（慢网下一次刷新就是数秒）。
func GetRedemptionsByKeys(keys []string) ([]*Redemption, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	// key 是保留字，必须按方言加引号：MySQL 上裸写 `key IN (...)` 直接语法错误（1064）。
	keyCol := "`key`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		keyCol = `"key"`
	}
	var rows []*Redemption
	err := DB.Where(keyCol+" IN ?", keys).Order("id desc").Find(&rows).Error
	return rows, err
}
