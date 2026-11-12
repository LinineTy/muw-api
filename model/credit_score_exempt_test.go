// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 白名单用户：违规照常检出、照常留存，但不自动扣分，也不写扣分明细。
func TestCreditScoreDeductionSkipsExemptUser(t *testing.T) {
	openCreditScoreLogTestDB(t)

	exempt := User{Username: "exempt", AffCode: "af01", CreditScore: 650, CreditScoreExempt: true}
	require.NoError(t, DB.Create(&exempt).Error)
	normal := User{Username: "normal", AffCode: "af02", CreditScore: 650}
	require.NoError(t, DB.Create(&normal).Error)

	log := &CreditScoreLog{Source: "local_keyword", Reason: "x"}
	applied, balance, err := ApplyCreditScoreDeduction(exempt.Id, "local_keyword", 50, 650, nil, 0, 0, log)
	require.NoError(t, err)
	assert.Zero(t, applied)
	assert.Zero(t, balance)

	var got User
	require.NoError(t, DB.First(&got, exempt.Id).Error)
	assert.Equal(t, 650, got.CreditScore, "白名单用户的分数不该变动")

	var count int64
	require.NoError(t, DB.Model(&CreditScoreLog{}).Count(&count).Error)
	assert.Zero(t, count, "豁免时不写扣分明细")

	// 非白名单用户照常扣分，证明豁免只作用于白名单。
	applied, balance, err = ApplyCreditScoreDeduction(normal.Id, "local_keyword", 50, 650, nil, 0, 0,
		&CreditScoreLog{Source: "local_keyword", Reason: "x"})
	require.NoError(t, err)
	assert.Equal(t, 50, applied)
	assert.Equal(t, 600, balance)
}

func TestGetUserCreditScoreExempt(t *testing.T) {
	openCreditScoreLogTestDB(t)

	on := User{Username: "on", AffCode: "af03", CreditScore: 650, CreditScoreExempt: true}
	off := User{Username: "off", AffCode: "af04", CreditScore: 650}
	require.NoError(t, DB.Create(&on).Error)
	require.NoError(t, DB.Create(&off).Error)

	got, err := GetUserCreditScoreExempt(on.Id)
	require.NoError(t, err)
	assert.True(t, got)

	got, err = GetUserCreditScoreExempt(off.Id)
	require.NoError(t, err)
	assert.False(t, got)

	got, err = GetUserCreditScoreExempt(0)
	require.NoError(t, err)
	assert.False(t, got)
}

// 存量库补列必须幂等。
func TestEnsureUserCreditScoreExemptColumn(t *testing.T) {
	openCreditScoreLogTestDB(t)
	require.NoError(t, ensureUserCreditScoreExemptColumn(DB))
	require.NoError(t, ensureUserCreditScoreExemptColumn(DB))
}
