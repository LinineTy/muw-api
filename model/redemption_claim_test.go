// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openRedemptionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Redemption{}, &RedemptionUse{}))
	prev := DB
	DB = db
	t.Cleanup(func() { DB = prev })
	return db
}

func newTestRedemption(key string, mutate func(*Redemption)) *Redemption {
	code := &Redemption{
		Key:     key,
		Name:    "code-" + key,
		Quota:   100,
		Type:    common.RedemptionCodeTypeTopup,
		MaxUses: 1,
		Status:  common.RedemptionCodeStatusEnabled,
	}
	if mutate != nil {
		mutate(code)
	}
	return code
}

// 领取页只列：点名给我的专属码 + 已上架陈列的公开码；已领、过期、用满、停用、
// 没上架的、别人的专属码都不出现。
func TestClaimableRedemptions(t *testing.T) {
	db := openRedemptionTestDB(t)

	exclusive := newTestRedemption("k-exclusive", func(r *Redemption) { r.AssignedUserId = 1 })
	listed := newTestRedemption("k-listed", func(r *Redemption) { r.Listed = true; r.MaxUses = 5 })
	hidden := newTestRedemption("k-hidden", nil)
	othersExclusive := newTestRedemption("k-other", func(r *Redemption) { r.AssignedUserId = 2 })
	full := newTestRedemption("k-full", func(r *Redemption) { r.Listed = true; r.UsedCount = 3; r.MaxUses = 3 })
	expired := newTestRedemption("k-expired", func(r *Redemption) { r.Listed = true; r.ExpiredTime = common.GetTimestamp() - 10 })
	disabled := newTestRedemption("k-disabled", func(r *Redemption) { r.Listed = true; r.Status = common.RedemptionCodeStatusDisabled })
	invite := newTestRedemption("k-invite", func(r *Redemption) { r.Type = common.RedemptionCodeTypeInvite; r.Quota = 0 })

	for _, code := range []*Redemption{exclusive, listed, hidden, othersExclusive, full, expired, disabled, invite} {
		require.NoError(t, db.Create(code).Error)
	}

	items, err := ClaimableRedemptions(1)
	require.NoError(t, err)
	require.Len(t, items, 2, "只该出现专属码与已上架公开码")
	assert.True(t, items[0].Exclusive)
	assert.Equal(t, 5, items[1].Remaining)

	// 领过之后从列表消失。
	require.NoError(t, db.Create(&RedemptionUse{RedemptionId: listed.Id, UserId: 1}).Error)
	items, err = ClaimableRedemptions(1)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, exclusive.Id, items[0].Id)

	// 别的用户看不到我的专属码，只看得到自己的专属码与公开码。
	items, err = ClaimableRedemptions(2)
	require.NoError(t, err)
	require.Len(t, items, 2)
	ids := []int{items[0].Id, items[1].Id}
	assert.Contains(t, ids, listed.Id)
	assert.Contains(t, ids, othersExclusive.Id)
}

// 按 id 领取前的资格校验：别人的专属码、没上架的码都不能领。
func TestRedeemByIdRejectsIneligibleCodes(t *testing.T) {
	db := openRedemptionTestDB(t)

	exclusive := newTestRedemption("k-exclusive", func(r *Redemption) { r.AssignedUserId = 1 })
	hidden := newTestRedemption("k-hidden", nil)
	invite := newTestRedemption("k-invite", func(r *Redemption) { r.Type = common.RedemptionCodeTypeInvite; r.Quota = 0 })
	for _, code := range []*Redemption{exclusive, hidden, invite} {
		require.NoError(t, db.Create(code).Error)
	}

	_, err := RedeemById(exclusive.Id, 2)
	assert.ErrorIs(t, err, ErrRedemptionInvalid, "别人的专属码不能领")

	_, err = RedeemById(hidden.Id, 1)
	assert.ErrorIs(t, err, ErrRedemptionInvalid, "没上架的码不能从领取页领")

	_, err = RedeemById(invite.Id, 1)
	assert.ErrorIs(t, err, ErrRedemptionTypeMismatch, "邀请码不是额度码")

	_, err = RedeemById(99999, 1)
	assert.ErrorIs(t, err, ErrRedemptionInvalid)
}

// 存量库补列必须幂等。
func TestEnsureRedemptionClaimColumns(t *testing.T) {
	openRedemptionTestDB(t)
	require.NoError(t, ensureRedemptionClaimColumns(DB))
	require.NoError(t, ensureRedemptionClaimColumns(DB))
}
