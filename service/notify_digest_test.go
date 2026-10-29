// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestModelSetDifferenceOnlyReportsRemovals(t *testing.T) {
	removed := modelSetDifference([]string{"a", "b", "c"}, []string{"b", "c", "d"})
	require.Equal(t, []string{"a"}, removed)
	require.Empty(t, modelSetDifference([]string{"a"}, []string{"a", "b"}))
	require.Nil(t, modelSetDifference(nil, []string{"a"}))
}

func TestModelSetDifferenceKeepsEveryRemovalInOrder(t *testing.T) {
	removed := modelSetDifference([]string{"z", "a", "m"}, []string{"m"})
	require.Equal(t, []string{"a", "z"}, removed)
}

func TestRunHealthDigestStaysSilentWhenEveryModelIsHealthy(t *testing.T) {
	previousDB := model.DB
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		model.DB = previousDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, database.AutoMigrate(&model.ChannelTestRecord{}))
	model.DB = database

	for i := 0; i < healthDigestMinSamples; i++ {
		require.NoError(t, database.Create(&model.ChannelTestRecord{
			ChannelId: 1, ModelName: "healthy-model", Success: true, CreatedAt: 1_800_000_000,
		}).Error)
	}

	summary, err := RunHealthDigest(1_800_000_100)
	require.NoError(t, err)
	require.Equal(t, 1, summary.Checked)
	require.Zero(t, summary.Flagged)
	require.Zero(t, summary.Notified)
}

func TestRunHealthDigestSkipsModelsWithoutEnoughSamples(t *testing.T) {
	previousDB := model.DB
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		model.DB = previousDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, database.AutoMigrate(&model.ChannelTestRecord{}))
	model.DB = database

	// 只有 3 条失败样本：达不到样本下限，不该进摘要
	for i := 0; i < 3; i++ {
		require.NoError(t, database.Create(&model.ChannelTestRecord{
			ChannelId: 1, ModelName: "flaky-model", Success: false, CreatedAt: 1_800_000_000,
		}).Error)
	}

	summary, err := RunHealthDigest(1_800_000_100)
	require.NoError(t, err)
	require.Equal(t, 1, summary.Checked)
	require.Zero(t, summary.Flagged)
}
