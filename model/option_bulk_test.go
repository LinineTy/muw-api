// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

func setupOptionBulkTest(t *testing.T) {
	t.Helper()
	previousDB := DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Option{}))
	DB = db

	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	setting := operation_setting.GetAlipaySetting()
	previousSetting := *setting
	t.Cleanup(func() {
		DB = previousDB
		common.OptionMap = previousMap
		*setting = previousSetting
	})
}

// 批量保存只放开支付宝直连这一组键；其它键必须走单条保存，
// 否则会绕过密钥合并、背景图本地化等副作用。
func TestUpdateOptionsBulkRejectsKeysOutsideAlipaySettings(t *testing.T) {
	setupOptionBulkTest(t)

	err := UpdateOptionsBulk(map[string]string{"ServerAddress": "https://example.com"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "cannot be saved in a batch")

	var count int64
	require.NoError(t, DB.Model(&Option{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestUpdateOptionsBulkAppliesAlipaySettings(t *testing.T) {
	setupOptionBulkTest(t)

	err := UpdateOptionsBulk(map[string]string{
		"alipay_setting.app_id":            "2021000000000000",
		"alipay_setting.private_key":       "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----",
		"alipay_setting.alipay_public_key": "public-key",
		"alipay_setting.timeout_express":   "15m",
	})
	require.NoError(t, err)

	setting := operation_setting.GetAlipaySetting()
	require.Equal(t, "2021000000000000", setting.AppId)
	require.Equal(t, "public-key", setting.AlipayPublicKey)
	require.Equal(t, "15m", setting.TimeoutExpress)

	var stored Option
	require.NoError(t, DB.Where(&Option{Key: "alipay_setting.private_key"}).First(&stored).Error)
	require.Contains(t, stored.Value, "BEGIN PRIVATE KEY")
	require.Equal(t, "2021000000000000", common.OptionMap["alipay_setting.app_id"])
}

// 只写半套密钥就打开开关，会在第一次下单时才发现签不了名；批量保存直接拦下。
func TestUpdateOptionsBulkRefusesIncompleteAlipayEnablement(t *testing.T) {
	setupOptionBulkTest(t)

	err := UpdateOptionsBulk(map[string]string{
		"alipay_setting.enabled": "true",
		"alipay_setting.app_id":  "2021000000000000",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "needs the app ID")

	require.False(t, operation_setting.GetAlipaySetting().Enabled)
	var count int64
	require.NoError(t, DB.Model(&Option{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestUpdateOptionsBulkRejectsInvalidTimeoutExpress(t *testing.T) {
	setupOptionBulkTest(t)

	err := UpdateOptionsBulk(map[string]string{"alipay_setting.timeout_express": "30 minutes"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "timeout_express")
}

func TestUpdateOptionsBulkRejectsUnknownAlipayKey(t *testing.T) {
	setupOptionBulkTest(t)

	err := UpdateOptionsBulk(map[string]string{"alipay_setting.unknown_field": "x"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not an Alipay setting")
}
