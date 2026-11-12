/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package model

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// Quota pool periods
const (
	QuotaPoolPeriodDaily   = "daily"
	QuotaPoolPeriodWeekly  = "weekly"
	QuotaPoolPeriodMonthly = "monthly"
)

// Amount types
const (
	QuotaPoolAmountFixed  = "fixed"
	QuotaPoolAmountRandom = "random"
)

// Balance rule modes
const (
	QuotaPoolBalanceOff   = "off"
	QuotaPoolBalanceBelow = "below" // 余额低于阈值才可领
	QuotaPoolBalanceAbove = "above" // 余额高于阈值才可领
)

// Record kinds
const (
	QuotaRecordKindClaim   = "claim"   // 领取：发放额度
	QuotaRecordKindCheckin = "checkin" // 打卡：只记录，不发额度
	QuotaRecordKindMakeup  = "makeup"  // 补签：把某一天补成有效签到日
)

var (
	ErrQuotaPoolDisabled          = errors.New("quota pool disabled")
	ErrQuotaPoolTimeRestricted    = errors.New("quota pool time restricted")
	ErrQuotaPoolPoolCapReached    = errors.New("quota pool cap reached")
	ErrQuotaPoolUserCapReached    = errors.New("quota pool user cap reached")
	ErrQuotaPoolBalanceNotAllowed = errors.New("quota pool balance not allowed")
	ErrQuotaPoolCountLimitReached = errors.New("quota pool count limit reached")
	ErrQuotaCheckinAlreadyToday   = errors.New("quota checkin already today")
	ErrMakeupDisabled             = errors.New("quota makeup disabled")
	ErrMakeupNoStreak             = errors.New("quota makeup has no streak to repair")
	ErrMakeupOutOfWindow          = errors.New("quota makeup target is out of the window")
	ErrMakeupNoCard               = errors.New("quota makeup card unavailable")
	ErrMakeupTargetChanged        = errors.New("quota makeup target changed")
)

// QuotaClaimRecord 领取/打卡记录：周期内累计计算 + 历史
// 全站周期与单用户周期粒度可不同，因此同时记录两个周期键。
type QuotaClaimRecord struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id" gorm:"not null;index"`
	PoolPeriodKey string `json:"pool_period_key" gorm:"type:varchar(16);index"` // 全站周期键，如 "2026-08-01" / "2026-W31" / "2026-08"
	UserPeriodKey string `json:"user_period_key" gorm:"type:varchar(16);index"` // 单用户周期键
	Quota         int    `json:"quota"`                                         // 发放额度（打卡为 0）
	Kind          string `json:"kind" gorm:"type:varchar(8);index"`             // claim | checkin | makeup
	ClaimedAt     int64  `json:"claimed_at" gorm:"bigint"`
	// BaseQuota 本次的理论额度（未乘连签倍率）；Rate 是实际生效的倍率。
	// 显示"抽到 5 元，按 25% 实发 1.25 元"靠这两个值。
	BaseQuota int     `json:"base_quota" gorm:"default:0"`
	Rate      float64 `json:"rate" gorm:"type:real;default:1"`
	// ForDate 补签记录补的是哪一天（YYYY-MM-DD）；其它记录为空。
	ForDate string `json:"for_date" gorm:"type:varchar(10);default:''"`
}

// QuotaMakeupCard 补签卡：永久有效，一次补一天。连签每满一个里程碑发一张，
// 同一连签周期内同一个里程碑不会重复发（按 granted_streak 记）。
type QuotaMakeupCard struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id" gorm:"not null;index"`
	Source        string `json:"source" gorm:"type:varchar(16);index"` // streak_reward
	GrantedAt     int64  `json:"granted_at" gorm:"bigint"`
	GrantedStreak int    `json:"granted_streak" gorm:"default:0"`
	UsedAt        int64  `json:"used_at" gorm:"bigint;index;default:0"`
	UsedFor       string `json:"used_for" gorm:"type:varchar(10);default:''"`
}

func (QuotaMakeupCard) TableName() string { return "quota_makeup_cards" }

func (QuotaClaimRecord) TableName() string {
	return "quota_claim_records"
}

// QuotaClaimLock 全局串行锁：并发领取时串行化，防止全站周期上限超发
// （仅 MySQL/PostgreSQL 需要；SQLite 单写者天然串行）
type QuotaClaimLock struct {
	Id int `gorm:"primaryKey"`
}

func (QuotaClaimLock) TableName() string {
	return "quota_claim_locks"
}

// ---- 周期键 ----

// quotaPoolPeriodKey 计算当前时间所属的周期键
func quotaPoolPeriodKey(period string, t time.Time) string {
	switch period {
	case QuotaPoolPeriodDaily:
		return t.Format("2006-01-02")
	case QuotaPoolPeriodMonthly:
		return t.Format("2006-01")
	default: // weekly
		year, week := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", year, week)
	}
}

// ---- 时间窗口规则 ----

type TimePeriod struct {
	Start string `json:"start"` // "HH:MM"
	End   string `json:"end"`   // "HH:MM"
}

type TimeWindow struct {
	Dates    []string     `json:"dates"`    // "YYYY-MM-DD"，空=不限
	Weekdays []int        `json:"weekdays"` // 0=周日 .. 6=周六，空=不限
	Periods  []TimePeriod `json:"periods"`  // 空=不限
}

func parseTimeWindows(rule string) []TimeWindow {
	var windows []TimeWindow
	if strings.TrimSpace(rule) == "" {
		return windows
	}
	if err := common.UnmarshalJsonStr(rule, &windows); err != nil {
		return windows
	}
	return windows
}

// matchesTimeRule 判断当前时间是否落在白名单窗口内；空规则视为不限制
func matchesTimeRule(rule string, t time.Time) bool {
	windows := parseTimeWindows(rule)
	if len(windows) == 0 {
		return true
	}
	dateStr := t.Format("2006-01-02")
	weekday := int(t.Weekday()) // 0=Sunday .. 6=Saturday
	nowMin := t.Hour()*60 + t.Minute()

	for _, w := range windows {
		// 日期/星期匹配（两者都为空 = 不限日期）
		dateMatch := len(w.Dates) == 0
		if !dateMatch {
			for _, d := range w.Dates {
				if d == dateStr {
					dateMatch = true
					break
				}
			}
		}
		weekdayMatch := len(w.Weekdays) == 0
		if !weekdayMatch {
			for _, wd := range w.Weekdays {
				if wd == weekday {
					weekdayMatch = true
					break
				}
			}
		}
		if !dateMatch || !weekdayMatch {
			continue
		}
		// 时间段匹配（空 = 不限时间）
		if len(w.Periods) == 0 {
			return true
		}
		for _, p := range w.Periods {
			startMin := parseHHMM(p.Start)
			endMin := parseHHMM(p.End)
			// start <= end 表示当天区间；start > end 表示跨午夜区间
			if startMin <= endMin {
				if nowMin >= startMin && nowMin < endMin {
					return true
				}
			} else {
				if nowMin >= startMin || nowMin < endMin {
					return true
				}
			}
		}
	}
	return false
}

func parseHHMM(s string) int {
	s = strings.TrimSpace(s)
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return -1
	}
	return h*60 + m
}

// ---- 周期累计统计（只统计领取记录，打卡不计入上限） ----

func globalPeriodGranted(tx *gorm.DB, poolPeriodKey string) (int, error) {
	var total int64
	err := tx.Model(&QuotaClaimRecord{}).
		Where("kind = ? AND pool_period_key = ?", QuotaRecordKindClaim, poolPeriodKey).
		Select("COALESCE(SUM(quota), 0)").Scan(&total).Error
	return int(total), err
}

func userPeriodGranted(tx *gorm.DB, userId int, userPeriodKey string) (int, error) {
	var total int64
	err := tx.Model(&QuotaClaimRecord{}).
		Where("kind = ? AND user_id = ? AND user_period_key = ?", QuotaRecordKindClaim, userId, userPeriodKey).
		Select("COALESCE(SUM(quota), 0)").Scan(&total).Error
	return int(total), err
}

func userPeriodClaimCount(tx *gorm.DB, userId int, userPeriodKey string) (int, error) {
	var count int64
	err := tx.Model(&QuotaClaimRecord{}).
		Where("kind = ? AND user_id = ? AND user_period_key = ?", QuotaRecordKindClaim, userId, userPeriodKey).
		Count(&count).Error
	return int(count), err
}

// hasCheckedInToday 判断用户当天是否已打卡（kind=checkin）
func hasCheckedInToday(userId int, now time.Time) (bool, error) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix()
	end := start + 86400
	var count int64
	err := DB.Model(&QuotaClaimRecord{}).
		Where("user_id = ? AND kind = ? AND claimed_at >= ? AND claimed_at < ?",
			userId, QuotaRecordKindCheckin, start, end).
		Count(&count).Error
	return count > 0, err
}

// ---- 领取/打卡 ----

// computeQuotaAmount 计算本次发放额度
func computeQuotaAmount(s *operation_setting.QuotaPoolSetting) int {
	if s.AmountType == QuotaPoolAmountRandom {
		if s.MaxAmount > s.MinAmount {
			return s.MinAmount + rand.Intn(s.MaxAmount-s.MinAmount+1)
		}
		return s.MinAmount
	}
	return s.Amount
}

// QuotaClaimStatus 当前周期领取状态（用户端展示用）
type QuotaClaimStatus struct {
	PoolPeriodKey     string `json:"pool_period_key"`
	UserPeriodKey     string `json:"user_period_key"`
	GlobalGranted     int    `json:"global_granted"` // 全站当前周期已发
	UserGranted       int    `json:"user_granted"`   // 用户当前周期已领额度
	UserCount         int    `json:"user_count"`     // 用户当前周期领取次数
	GlobalCapReached  bool   `json:"global_cap_reached"`
	UserCapReached    bool   `json:"user_cap_reached"`
	CountLimitReached bool   `json:"count_limit_reached"`
	TimeOpen          bool   `json:"time_open"`
	BalanceAllowed    bool   `json:"balance_allowed"`
	CheckedInToday    bool   `json:"checked_in_today"`
	TotalClaims       int64  `json:"total_claims"` // 生命周期累计领取次数
	TotalQuota        int64  `json:"total_quota"`  // 生命周期累计领取额度

	// 连续签到与倍率：StreakDays 是截至今天（今天未签则截至昨天）的连签天数，
	// CurrentRate 是下一次领取实际生效的倍率。
	StreakDays   int     `json:"streak_days"`
	CurrentRate  float64 `json:"current_rate"`
	NextTierDays int     `json:"next_tier_days"`
	NextTierRate float64 `json:"next_tier_rate"`

	// 补签：MakeupTargetDate 是唯一可补的那一天（连签起点前一天），
	// MakeupAvailable 为真表示有卡且在窗口内。
	MakeupCards      int    `json:"makeup_cards"`
	MakeupAvailable  bool   `json:"makeup_available"`
	MakeupTargetDate string `json:"makeup_target_date"`
}

// GetQuotaClaimStatus 计算当前周期领取状态（只读，不发放）
func GetQuotaClaimStatus(userId int) (*QuotaClaimStatus, error) {
	setting := operation_setting.GetQuotaPoolSetting()
	now := time.Now()
	poolKey := quotaPoolPeriodKey(setting.PoolPeriod, now)
	userKey := quotaPoolPeriodKey(setting.UserPeriod, now)
	status := &QuotaClaimStatus{
		PoolPeriodKey:  poolKey,
		UserPeriodKey:  userKey,
		TimeOpen:       matchesTimeRule(setting.TimeRule, now),
		BalanceAllowed: true,
	}

	checkedIn, err := hasCheckedInToday(userId, now)
	if err != nil {
		return nil, err
	}
	status.CheckedInToday = checkedIn

	if setting.BalanceMode != QuotaPoolBalanceOff {
		quota, err := GetUserQuota(userId, false)
		if err != nil {
			return nil, err
		}
		if setting.BalanceMode == QuotaPoolBalanceBelow {
			status.BalanceAllowed = quota < setting.BalanceLimit
		} else {
			status.BalanceAllowed = quota > setting.BalanceLimit
		}
	}

	// 周期统计总是返回（即便未配置对应上限），"到顶"标志仅在配置了上限时判定。
	// 这样用户始终能看到已领次数/额度，而不是因未配置上限而恒显示 0。
	if g, err := globalPeriodGranted(DB, poolKey); err != nil {
		return nil, err
	} else {
		status.GlobalGranted = g
		status.GlobalCapReached = setting.PoolPeriodCap > 0 && g >= setting.PoolPeriodCap
	}
	if g, err := userPeriodGranted(DB, userId, userKey); err != nil {
		return nil, err
	} else {
		status.UserGranted = g
		// 单次发放最小量：fixed=Amount，random=MinAmount
		minClaim := setting.Amount
		if setting.AmountType == QuotaPoolAmountRandom {
			minClaim = setting.MinAmount
		}
		// 剩余空间已小于单次最小发放时同样视为到顶：此时任何一次领取都会被后端
		// 拒绝（granted+quotaAwarded > cap），前端应禁用按钮而不是点了再报错。
		status.UserCapReached = setting.UserPeriodCap > 0 &&
			(g >= setting.UserPeriodCap || g+minClaim > setting.UserPeriodCap)
	}
	if c, err := userPeriodClaimCount(DB, userId, userKey); err != nil {
		return nil, err
	} else {
		status.UserCount = c
		status.CountLimitReached = setting.UserPeriodCountLimit > 0 && c >= setting.UserPeriodCountLimit
	}

	// 生命周期累计（只统计领取）
	DB.Model(&QuotaClaimRecord{}).
		Where("user_id = ? AND kind = ?", userId, QuotaRecordKindClaim).Count(&status.TotalClaims)
	DB.Model(&QuotaClaimRecord{}).
		Where("user_id = ? AND kind = ?", userId, QuotaRecordKindClaim).
		Select("COALESCE(SUM(quota), 0)").Scan(&status.TotalQuota)

	// 连签与倍率：今天已签就从今天算，否则从昨天算（当天还没签不算断签）。
	streakEnd := now
	if !checkedIn {
		streakEnd = now.AddDate(0, 0, -1)
	}
	status.StreakDays = consecutiveStreakDaysEndingAt(userId, streakEnd)
	status.CurrentRate = activityRate(setting, status.StreakDays+1)
	status.NextTierDays, status.NextTierRate = nextActivityTier(setting, status.StreakDays+1)

	status.MakeupCards = countUnusedMakeupCards(userId)
	if setting.MakeupEnabled {
		if target, ok := makeupTargetDate(userId, now, setting.MakeupWindowDays); ok {
			status.MakeupTargetDate = target
			status.MakeupAvailable = status.MakeupCards > 0
		}
	}

	return status, nil
}

// GetUserQuotaClaimRecords 获取用户在时间戳区间内的领取/打卡记录（日历按天聚合用）
func GetUserQuotaClaimRecords(userId int, startTs, endTs int64) ([]QuotaClaimRecord, error) {
	var records []QuotaClaimRecord
	err := DB.Where("user_id = ? AND claimed_at >= ? AND claimed_at < ?", userId, startTs, endTs).
		Order("claimed_at asc").Find(&records).Error
	return records, err
}

// ---- 连续签到 / 倍率 / 补签 ----

// quotaDayKey 把一个时刻归一成本地日期的字符串键（YYYY-MM-DD）。
func quotaDayKey(t time.Time) string {
	local := t.In(time.Local)
	return local.Format("2006-01-02")
}

// quotaDayStart 返回该时刻所在日的本地零点。
func quotaDayStart(t time.Time) time.Time {
	local := t.In(time.Local)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)
}

// activeDaySet 取用户最近一段时间里的"有效签到日"：领取 / 打卡按发生日算，
// 补签按它补的那一天算（for_date）。
func activeDaySet(userId int, since time.Time) (map[string]bool, error) {
	var rows []QuotaClaimRecord
	err := DB.Select("kind", "claimed_at", "for_date").
		Where("user_id = ? AND (claimed_at >= ? OR kind = ?)", userId, since.Unix(), QuotaRecordKindMakeup).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.Kind == QuotaRecordKindMakeup {
			if row.ForDate != "" {
				set[row.ForDate] = true
			}
			continue
		}
		set[quotaDayKey(time.Unix(row.ClaimedAt, 0))] = true
	}
	return set, nil
}

// consecutiveStreakDaysEndingAt 从 end 那天往前数连续有记录的天数；end 当天没有记录
// 就返回 0（调用方自己决定是否回退一天）。
func consecutiveStreakDaysEndingAt(userId int, end time.Time) int {
	start := quotaDayStart(end)
	set, err := activeDaySet(userId, start.AddDate(0, 0, -400))
	if err != nil {
		return 0
	}
	days := 0
	for cursor := start; set[quotaDayKey(cursor)]; cursor = cursor.AddDate(0, 0, -1) {
		days++
	}
	return days
}

// streakStartDay 当前连签区间的第一天；没有连签时 ok=false。
func streakStartDay(userId int, now time.Time) (time.Time, int, bool) {
	end := quotaDayStart(now)
	set, err := activeDaySet(userId, end.AddDate(0, 0, -400))
	if err != nil {
		return time.Time{}, 0, false
	}
	if !set[quotaDayKey(end)] {
		end = end.AddDate(0, 0, -1)
	}
	if !set[quotaDayKey(end)] {
		return time.Time{}, 0, false
	}
	cursor := end
	days := 0
	for set[quotaDayKey(cursor)] {
		days++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return cursor.AddDate(0, 0, 1), days, true
}

// activityRate 连签档位：按 min_days 降序取第一个命中，都不中时用默认倍率。
// 未配置（档位为空且默认倍率为 0）时按 1 处理，保持不配置时的原有发放行为。
func activityRate(s *operation_setting.QuotaPoolSetting, streakDays int) float64 {
	if s == nil {
		return 1
	}
	best := s.DefaultRate
	if best == 0 {
		best = 1
	}
	bestMin := -1
	for _, tier := range s.ActivityTiers {
		if tier.MinDays < 0 || tier.Rate < 0 {
			continue
		}
		if streakDays < tier.MinDays {
			continue
		}
		if tier.MinDays > bestMin {
			bestMin = tier.MinDays
			best = tier.Rate
		}
	}
	if best < 0 {
		return 0
	}
	return best
}

// nextActivityTier 下一次能升到的档位（用于展示"再签 N 天升到 X%"）。
func nextActivityTier(s *operation_setting.QuotaPoolSetting, streakDays int) (int, float64) {
	if s == nil {
		return 0, 0
	}
	bestDays := 0
	bestRate := 0.0
	for _, tier := range s.ActivityTiers {
		if tier.MinDays <= streakDays || tier.Rate < 0 {
			continue
		}
		if bestDays == 0 || tier.MinDays < bestDays {
			bestDays = tier.MinDays
			bestRate = tier.Rate
		}
	}
	return bestDays, bestRate
}

// makeupTargetDate 唯一可补的那一天：连签起点前一天。超出窗口或没有连签时 ok=false。
// 只允许从最近的断点开始顺序补：补完这一天，下一个断点才会成为新的目标。
func makeupTargetDate(userId int, now time.Time, windowDays int) (string, bool) {
	start, _, ok := streakStartDay(userId, now)
	if !ok {
		return "", false
	}
	target := start.AddDate(0, 0, -1)
	if windowDays > 0 && target.Before(quotaDayStart(now).AddDate(0, 0, -(windowDays-1))) {
		return "", false
	}
	return quotaDayKey(target), true
}

func countUnusedMakeupCards(userId int) int {
	var count int64
	DB.Model(&QuotaMakeupCard{}).Where("user_id = ? AND used_at = 0", userId).Count(&count)
	return int(count)
}

// GrantMakeupCardsIfDue 连签达到里程碑时发补签卡：每满 milestone 天一张，最多
// 持有 maxCards 张。同一连签周期内按"已发数量"去重，用掉卡不会导致重复发放。
// 失败只记日志，不影响领取本身。
func GrantMakeupCardsIfDue(userId int, streakDays int) {
	setting := operation_setting.GetQuotaPoolSetting()
	if !setting.MakeupEnabled || setting.MakeupMilestoneDays <= 0 || streakDays <= 0 {
		return
	}
	if err := grantMakeupCards(userId, streakDays, setting); err != nil {
		common.SysLog(fmt.Sprintf("grant quota makeup cards failed: user=%d streak=%d err=%v", userId, streakDays, err))
	}
}

func grantMakeupCards(userId int, streakDays int, setting *operation_setting.QuotaPoolSetting) error {
	start, _, ok := streakStartDay(userId, time.Now())
	if !ok {
		return nil
	}
	due := streakDays / setting.MakeupMilestoneDays
	if due <= 0 {
		return nil
	}
	var granted int64
	if err := DB.Model(&QuotaMakeupCard{}).
		Where("user_id = ? AND source = ? AND granted_at >= ?", userId, "streak_reward", start.Unix()).
		Count(&granted).Error; err != nil {
		return err
	}
	held := countUnusedMakeupCards(userId)
	maxCards := setting.MakeupMaxCards
	for int(granted) < due {
		if maxCards > 0 && held >= maxCards {
			break
		}
		card := &QuotaMakeupCard{
			UserId:        userId,
			Source:        "streak_reward",
			GrantedAt:     common.GetTimestamp(),
			GrantedStreak: int(granted+1) * setting.MakeupMilestoneDays,
		}
		if err := DB.Create(card).Error; err != nil {
			return err
		}
		granted++
		held++
	}
	return nil
}

// makeupDayAlreadyRepaired 该用户这一天是否已经有补签记录。查重必须按 kind + for_date
// 同时收窄：领取记录不带 for_date，不按 kind 过滤就会把同一天的正常领取当成"补过了"。
func makeupDayAlreadyRepaired(tx *gorm.DB, userId int, target string) (bool, error) {
	if target == "" {
		return false, nil
	}
	var duplicated int64
	if err := tx.Model(&QuotaClaimRecord{}).
		Where("user_id = ? AND kind = ? AND for_date = ?", userId, QuotaRecordKindMakeup, target).
		Count(&duplicated).Error; err != nil {
		return false, err
	}
	return duplicated > 0, nil
}

// ClaimMakeup 用一张补签卡把"连签起点前一天"补成有效签到日。
// 只能从最近的断点开始顺序补（补完一天，前一个断点才会成为新的目标）。
func ClaimMakeup(userId int) (*QuotaClaimRecord, error) {
	setting := operation_setting.GetQuotaPoolSetting()
	if !setting.MakeupEnabled {
		return nil, ErrMakeupDisabled
	}
	now := time.Now()
	target, ok := makeupTargetDate(userId, now, setting.MakeupWindowDays)
	if !ok {
		if _, _, hasStreak := streakStartDay(userId, now); !hasStreak {
			return nil, ErrMakeupNoStreak
		}
		return nil, ErrMakeupOutOfWindow
	}
	record := &QuotaClaimRecord{
		UserId:    userId,
		Kind:      QuotaRecordKindMakeup,
		Quota:     0,
		BaseQuota: 0,
		Rate:      1,
		ForDate:   target,
		ClaimedAt: common.GetTimestamp(),
	}
	periodNow := time.Unix(record.ClaimedAt, 0)
	record.PoolPeriodKey = quotaPoolPeriodKey(setting.PoolPeriod, periodNow)
	record.UserPeriodKey = quotaPoolPeriodKey(setting.UserPeriod, periodNow)

	err := DB.Transaction(func(tx *gorm.DB) error {
		var card QuotaMakeupCard
		if err := lockForUpdate(tx).Where("user_id = ? AND used_at = 0", userId).
			Order("id asc").First(&card).Error; err != nil {
			return ErrMakeupNoCard
		}
		// 同一天只能补一次：两个并发请求会各锁到一张卡，后到的那个在这里被挡住，
		// 免得拿第二张卡把同一天补两遍（检查走事务句柄，与插入同一个连接）。
		repaired, err := makeupDayAlreadyRepaired(tx, userId, target)
		if err != nil {
			return err
		}
		if repaired {
			return ErrMakeupTargetChanged
		}
		res := tx.Model(&QuotaMakeupCard{}).
			Where("id = ? AND used_at = 0", card.Id).
			Updates(map[string]interface{}{"used_at": record.ClaimedAt, "used_for": target})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrMakeupNoCard
		}
		return tx.Create(record).Error
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

// ClaimQuota 用户从额度池领取（规则校验 + 发放），照 UserCheckin 的跨库事务写法
func ClaimQuota(userId int) (*QuotaClaimRecord, error) {
	setting := operation_setting.GetQuotaPoolSetting()
	if !setting.Enabled {
		return nil, ErrQuotaPoolDisabled
	}

	now := time.Now()
	poolKey := quotaPoolPeriodKey(setting.PoolPeriod, now)
	userKey := quotaPoolPeriodKey(setting.UserPeriod, now)

	// 规则1 时间窗口
	if !matchesTimeRule(setting.TimeRule, now) {
		return nil, ErrQuotaPoolTimeRestricted
	}

	// 规则4 余额门槛（在事务外读一次即可，无需外部 API）
	if setting.BalanceMode != QuotaPoolBalanceOff {
		quota, qErr := GetUserQuota(userId, false)
		if qErr != nil {
			return nil, qErr
		}
		if setting.BalanceMode == QuotaPoolBalanceBelow && quota >= setting.BalanceLimit {
			return nil, ErrQuotaPoolBalanceNotAllowed
		}
		if setting.BalanceMode == QuotaPoolBalanceAbove && quota <= setting.BalanceLimit {
			return nil, ErrQuotaPoolBalanceNotAllowed
		}
	}

	baseQuota := computeQuotaAmount(setting)
	// 连签倍率：今天这一次签完之后的天数 = 截至昨天的连签 + 1。
	streakDays := consecutiveStreakDaysEndingAt(userId, now.AddDate(0, 0, -1)) + 1
	rate := activityRate(setting, streakDays)
	quotaAwarded := int(math.Round(float64(baseQuota) * rate))
	if quotaAwarded < 0 {
		quotaAwarded = 0
	}

	record := &QuotaClaimRecord{
		UserId:        userId,
		PoolPeriodKey: poolKey,
		UserPeriodKey: userKey,
		Quota:         quotaAwarded,
		BaseQuota:     baseQuota,
		Rate:          rate,
		Kind:          QuotaRecordKindClaim,
		ClaimedAt:     now.Unix(),
	}

	var (
		saved *QuotaClaimRecord
		err   error
	)
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		saved, err = claimQuotaWithoutTransaction(record, setting, quotaAwarded, poolKey, userKey)
	} else {
		saved, err = claimQuotaWithTransaction(record, setting, quotaAwarded, poolKey, userKey)
	}
	if err != nil {
		return nil, err
	}
	GrantMakeupCardsIfDue(userId, streakDays)
	return saved, nil
}

// CheckInQuota 用户打卡（不发额度，只记录），每天一次
func CheckInQuota(userId int) (*QuotaClaimRecord, error) {
	setting := operation_setting.GetQuotaPoolSetting()
	if !setting.Enabled {
		return nil, ErrQuotaPoolDisabled
	}

	now := time.Now()
	if !matchesTimeRule(setting.TimeRule, now) {
		return nil, ErrQuotaPoolTimeRestricted
	}

	checkedIn, err := hasCheckedInToday(userId, now)
	if err != nil {
		return nil, err
	}
	if checkedIn {
		return nil, ErrQuotaCheckinAlreadyToday
	}

	record := &QuotaClaimRecord{
		UserId:        userId,
		PoolPeriodKey: quotaPoolPeriodKey(setting.PoolPeriod, now),
		UserPeriodKey: quotaPoolPeriodKey(setting.UserPeriod, now),
		Quota:         0,
		Kind:          QuotaRecordKindCheckin,
		ClaimedAt:     now.Unix(),
	}
	if err := DB.Create(record).Error; err != nil {
		return nil, err
	}
	GrantMakeupCardsIfDue(userId, consecutiveStreakDaysEndingAt(userId, now))
	return record, nil
}

// claimQuotaWithTransaction MySQL / PostgreSQL 事务
func claimQuotaWithTransaction(record *QuotaClaimRecord, setting *operation_setting.QuotaPoolSetting, quotaAwarded int, poolKey, userKey string) (*QuotaClaimRecord, error) {
	err := DB.Transaction(func(tx *gorm.DB) error {
		// 锁全局锁行，串行化所有并发领取，避免并发超发全站周期上限
		var lock QuotaClaimLock
		if err := lockForUpdate(tx).Where("id = ?", 1).First(&lock).Error; err != nil {
			return err
		}

		// 规则2 全站周期总额上限
		if setting.PoolPeriodCap > 0 {
			granted, err := globalPeriodGranted(tx, poolKey)
			if err != nil {
				return err
			}
			if granted+quotaAwarded > setting.PoolPeriodCap {
				return ErrQuotaPoolPoolCapReached
			}
		}
		// 规则3 单用户周期额度上限
		if setting.UserPeriodCap > 0 {
			granted, err := userPeriodGranted(tx, record.UserId, userKey)
			if err != nil {
				return err
			}
			if granted+quotaAwarded > setting.UserPeriodCap {
				return ErrQuotaPoolUserCapReached
			}
		}
		// 规则5 单用户周期领取次数
		if setting.UserPeriodCountLimit > 0 {
			count, err := userPeriodClaimCount(tx, record.UserId, userKey)
			if err != nil {
				return err
			}
			if count >= setting.UserPeriodCountLimit {
				return ErrQuotaPoolCountLimitReached
			}
		}

		if err := tx.Create(record).Error; err != nil {
			return err
		}
		return tx.Model(&User{}).Where("id = ?", record.UserId).
			Update("quota", gorm.Expr("quota + ?", quotaAwarded)).Error
	})
	if err != nil {
		return nil, err
	}
	go func() {
		_ = cacheIncrUserQuota(record.UserId, int64(quotaAwarded))
	}()
	return record, nil
}

// claimQuotaWithoutTransaction SQLite 顺序操作 + 手动回滚
func claimQuotaWithoutTransaction(record *QuotaClaimRecord, setting *operation_setting.QuotaPoolSetting, quotaAwarded int, poolKey, userKey string) (*QuotaClaimRecord, error) {
	// 规则2 全站周期总额上限
	if setting.PoolPeriodCap > 0 {
		granted, err := globalPeriodGranted(DB, poolKey)
		if err != nil {
			return nil, err
		}
		if granted+quotaAwarded > setting.PoolPeriodCap {
			return nil, ErrQuotaPoolPoolCapReached
		}
	}
	// 规则3 单用户周期额度上限
	if setting.UserPeriodCap > 0 {
		granted, err := userPeriodGranted(DB, record.UserId, userKey)
		if err != nil {
			return nil, err
		}
		if granted+quotaAwarded > setting.UserPeriodCap {
			return nil, ErrQuotaPoolUserCapReached
		}
	}
	// 规则5 单用户周期领取次数
	if setting.UserPeriodCountLimit > 0 {
		count, err := userPeriodClaimCount(DB, record.UserId, userKey)
		if err != nil {
			return nil, err
		}
		if count >= setting.UserPeriodCountLimit {
			return nil, ErrQuotaPoolCountLimitReached
		}
	}

	if err := DB.Create(record).Error; err != nil {
		return nil, err
	}
	if err := IncreaseUserQuota(record.UserId, quotaAwarded, true); err != nil {
		DB.Delete(record)
		return nil, err
	}
	return record, nil
}
