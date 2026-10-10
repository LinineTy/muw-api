// @muw-owned
package model

import (
	"sort"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 选路索引现在由分配表决定：关掉一条分配，该渠道必须从 (组, 模型) 的候选里消失。
func TestInitChannelCacheUsesAssignments(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}, &ChannelModelSetting{}))
	prev, prevLog := DB, LOG_DB
	DB, LOG_DB = db, db
	prevMem := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() {
		DB, LOG_DB = prev, prevLog
		common.MemoryCacheEnabled = prevMem
	})

	require.NoError(t, db.Create(&Channel{Id: 1, Name: "official", Key: "sk-1", Group: "high", Models: "m1", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "commandcode", Key: "sk-2", Group: "high", Models: "m1", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "high", Model: "m1", ChannelId: 2, Enabled: true}).Error)
	require.NoError(t, ensureModelGroupTables(db))
	require.NoError(t, BackfillModelGroupsFromLegacy(db))

	InitChannelCache()
	got := candidatesLocked("high", "m1")
	require.Equal(t, []int{1, 2}, got)

	// "官方渠道不给用" —— 关掉官方那条分配
	require.NoError(t, SetAssignmentEnabled(1, "high", "m1", false))
	InitChannelCache()
	got = candidatesLocked("high", "m1")
	require.Equal(t, []int{2}, got, "关掉的渠道不该再出现在候选里")
}

func candidatesLocked(group, model string) []int {
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()
	ids := append([]int{}, group2model2channels[group][model]...)
	sort.Ints(ids)
	return ids
}
