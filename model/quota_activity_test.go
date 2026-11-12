// @muw-owned
package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openQuotaPoolTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &QuotaClaimRecord{}, &QuotaMakeupCard{}, &QuotaClaimLock{}))
	prev := DB
	DB = db
	t.Cleanup(func() { DB = prev })
	return db
}

func seedActiveDays(t *testing.T, db *gorm.DB, userId int, now time.Time, days int) {
	t.Helper()
	start := quotaDayStart(now)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, -i)
		require.NoError(t, db.Create(&QuotaClaimRecord{
			UserId:    userId,
			Kind:      QuotaRecordKindClaim,
			ClaimedAt: day.Add(10 * time.Hour).Unix(),
		}).Error)
	}
}

// 倍率：命中最高档为止，配置为空时按 1 处理（不改变原有发放）。
func TestActivityRate(t *testing.T) {
	setting := &operation_setting.QuotaPoolSetting{
		DefaultRate: 0.25,
		ActivityTiers: []operation_setting.ActivityTier{
			{MinDays: 3, Rate: 0.5},
			{MinDays: 7, Rate: 1},
			{MinDays: 30, Rate: 2},
		},
	}
	assert.Equal(t, 0.25, activityRate(setting, 0))
	assert.Equal(t, 0.25, activityRate(setting, 2))
	assert.Equal(t, 0.5, activityRate(setting, 3))
	assert.Equal(t, 1.0, activityRate(setting, 7))
	assert.Equal(t, 2.0, activityRate(setting, 45), "超过最高档后沿用该档")

	assert.Equal(t, 1.0, activityRate(&operation_setting.QuotaPoolSetting{}, 5),
		"未配置档位时按 1 处理，发放行为不变")

	// 下次能升到的档位
	days, rate := nextActivityTier(setting, 3)
	assert.Equal(t, 7, days)
	assert.Equal(t, 1.0, rate)
}

func TestConsecutiveStreakDays(t *testing.T) {
	db := openQuotaPoolTestDB(t)
	now := time.Now()
	seedActiveDays(t, db, 1, now, 3)

	assert.Equal(t, 3, consecutiveStreakDaysEndingAt(1, now))
	// 从更早的一天往前数：昨天的连签是 2（昨天 + 前天）
	assert.Equal(t, 2, consecutiveStreakDaysEndingAt(1, now.AddDate(0, 0, -1)))
	assert.Equal(t, 0, consecutiveStreakDaysEndingAt(1, now.AddDate(0, 0, 1)))

	// 断一天就断：补签记录按 for_date 计入
	gap := quotaDayKey(quotaDayStart(now).AddDate(0, 0, -3))
	require.NoError(t, db.Create(&QuotaClaimRecord{
		UserId:  1,
		Kind:    QuotaRecordKindMakeup,
		ForDate: gap,
	}).Error)
	assert.Equal(t, 4, consecutiveStreakDaysEndingAt(1, now))
}

// 只能补"连签起点前一天"：补完这一天，下一个断点才成为新的目标。
func TestMakeupTargetAndClaim(t *testing.T) {
	db := openQuotaPoolTestDB(t)
	setting := operation_setting.GetQuotaPoolSetting()
	prev := *setting
	t.Cleanup(func() { *setting = prev })
	setting.MakeupEnabled = true
	setting.MakeupMilestoneDays = 30
	setting.MakeupMaxCards = 3
	setting.MakeupWindowDays = 30

	now := time.Now()
	seedActiveDays(t, db, 7, now, 2) // 今天 + 昨天

	target, ok := makeupTargetDate(7, now, 30)
	require.True(t, ok)
	assert.Equal(t, quotaDayKey(quotaDayStart(now).AddDate(0, 0, -2)), target)

	// 没卡不能补
	_, err := ClaimMakeup(7)
	assert.ErrorIs(t, err, ErrMakeupNoCard)

	require.NoError(t, db.Create(&QuotaMakeupCard{UserId: 7, Source: "streak_reward", GrantedAt: now.Unix()}).Error)
	require.NoError(t, db.Create(&QuotaMakeupCard{UserId: 7, Source: "streak_reward", GrantedAt: now.Unix()}).Error)

	record, err := ClaimMakeup(7)
	require.NoError(t, err)
	assert.Equal(t, QuotaRecordKindMakeup, record.Kind)
	assert.Equal(t, target, record.ForDate)

	// 补完这一天，目标前移一天；再补一次消耗第二张卡
	nextTarget, ok := makeupTargetDate(7, now, 30)
	require.True(t, ok)
	assert.NotEqual(t, target, nextTarget)

	_, err = ClaimMakeup(7)
	require.NoError(t, err)

	// 两张卡用完
	_, err = ClaimMakeup(7)
	assert.ErrorIs(t, err, ErrMakeupNoCard)
}

// 补签天的查重口径：只认 kind=makeup 且 for_date 相同的那一天；同一天的正常领取不算补过。
func TestMakeupDayAlreadyRepaired(t *testing.T) {
	db := openQuotaPoolTestDB(t)
	day := quotaDayKey(quotaDayStart(time.Now()).AddDate(0, 0, -2))

	require.NoError(t, db.Create(&QuotaClaimRecord{
		UserId:    3,
		Kind:      QuotaRecordKindClaim,
		ClaimedAt: time.Now().Unix(),
	}).Error)
	repaired, err := makeupDayAlreadyRepaired(db, 3, day)
	require.NoError(t, err)
	assert.False(t, repaired, "当天的正常领取不算补过这一天")

	require.NoError(t, db.Create(&QuotaClaimRecord{
		UserId:    3,
		Kind:      QuotaRecordKindMakeup,
		ForDate:   day,
		ClaimedAt: time.Now().Unix(),
	}).Error)
	repaired, err = makeupDayAlreadyRepaired(db, 3, day)
	require.NoError(t, err)
	assert.True(t, repaired)

	repaired, err = makeupDayAlreadyRepaired(db, 4, day)
	require.NoError(t, err)
	assert.False(t, repaired, "别人补的同一天不影响本用户")
}

// 补签窗口外的断点不给补。
func TestMakeupWindow(t *testing.T) {
	db := openQuotaPoolTestDB(t)
	setting := operation_setting.GetQuotaPoolSetting()
	prev := *setting
	t.Cleanup(func() { *setting = prev })
	setting.MakeupEnabled = true
	setting.MakeupWindowDays = 3

	now := time.Now()
	seedActiveDays(t, db, 9, now, 2)
	require.NoError(t, db.Create(&QuotaMakeupCard{UserId: 9, Source: "streak_reward", GrantedAt: now.Unix()}).Error)

	// 目标日 = 今天-2 天，窗口 3 天（今天、昨天、前天）→ 仍在窗口内
	_, ok := makeupTargetDate(9, now, 3)
	assert.True(t, ok)

	// 窗口收到 2 天 → 前天已超窗口
	_, ok = makeupTargetDate(9, now, 2)
	assert.False(t, ok)
}
