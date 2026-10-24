// @muw-owned

package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 组收敛的兜底目标必须是"当前仍然存在的用户分组"：
//   - 没有 ended 订阅可参考时，回落运营配置的默认用户分组，而不是代码内建的历史组名；
//   - 历史订阅行里已下线/更名的组名（既不在组优先级阶梯、也不在分组倍率配置里）既不参与
//     锚点竞争，也不会作为兜底目标写回 users.group。
func TestGroupFallbackUsesConfiguredDefaultGroup(t *testing.T) {
	previous := common.DefaultUserGroup
	common.DefaultUserGroup = "tier0"
	t.Cleanup(func() { common.DefaultUserGroup = previous })

	anchorTestEnv(t, `{"tier0":10,"v2":30}`)
	seedGPUser(t, 9010, "tier0")

	_, err := PinUserGroupTx(DB, 9010, "v2", GroupPinSourceAdmin, "", 1)
	require.NoError(t, err)
	require.Equal(t, "v2", gpUserGroup(t, 9010))

	var pin GroupPin
	require.NoError(t, DB.Where("user_id = ?", 9010).First(&pin).Error)
	_, changed, err := ReleaseGroupPinTx(DB, pin.Id, 1, "release")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "tier0", gpUserGroup(t, 9010), "无 ended 订阅可参考时回落运营配置的默认分组")
}

// 降级目标指向已下线的组名：归一为默认分组，而不是把人写进旧组。
func TestGroupFallbackNormalizesRetiredDrainTarget(t *testing.T) {
	anchorTestEnv(t, `{"default":1,"v1":20}`)
	seedAnchorPlan(t, 9110, "v1", "tier0-trail", "gx-retired")
	seedGPUser(t, 9011, "default")
	buyAnchorPlan(t, 9011, 9110)
	require.Equal(t, "v1", gpUserGroup(t, 9011))

	assert.True(t, forceExpireSubs(t, 9011, 9110), "唯一订阅到期应掉组")
	assert.Equal(t, "default", gpUserGroup(t, 9011), "已下线的降级目标归一为默认分组")
}

// 活跃订阅的升级组已下线、同时钉着一个有效组：有效锚点胜出，脏锚点不写回 users.group。
func TestGroupFallbackSkipsRetiredAnchorGroup(t *testing.T) {
	anchorTestEnv(t, `{"tier0":10,"v2":30}`)
	previousRatios := ratio_setting.GroupRatio2JSONString()
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"tier0":1,"translate":1}`))
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios)) })

	seedGPUser(t, 9012, "tier0")
	_, err := PinUserGroupTx(DB, 9012, "v2", GroupPinSourceAdmin, "", 1)
	require.NoError(t, err)
	require.Equal(t, "v2", gpUserGroup(t, 9012))

	// 脏锚点先落库（先被遍历到）：同为零优先级时也不得胜出。
	seedGPSubFull(t, 9212, 9012, 9112, "tier0-trail", "", 15*86400)
	seedGPSubFull(t, 9213, 9012, 9113, "translate", "", 15*86400)

	var pin GroupPin
	require.NoError(t, DB.Where("user_id = ?", 9012).First(&pin).Error)
	_, changed, err := ReleaseGroupPinTx(DB, pin.Id, 1, "release")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "translate", gpUserGroup(t, 9012), "已下线的锚点组不参与竞争")
}

// 旧格式订阅行（三个组快照字段全空，快照上线前的历史购买）到期后必须回落默认用户组，
// 不能把用户永久留在购买时升上去的组（假永久）。
func TestLegacySubscriptionExpiryFallsBackToDefaultGroup(t *testing.T) {
	previousDefault := common.DefaultUserGroup
	common.DefaultUserGroup = "tier0"
	t.Cleanup(func() { common.DefaultUserGroup = previousDefault })

	anchorTestEnv(t, `{"tier0":10,"tier1":11}`)
	seedGPUser(t, 9201, "tier1")
	now := GetDBTimestamp()
	require.NoError(t, DB.Create(&UserSubscription{
		UserId: 9201, PlanId: 999, StartTime: now - 100, EndTime: now - 1,
		Status: "active", Source: "order",
	}).Error)

	downgraded, err := LazyExpireUserSubscriptions(9201)
	require.NoError(t, err)
	assert.True(t, downgraded, "旧格式行到期应触发回落")
	assert.Equal(t, "tier0", gpUserGroup(t, 9201))
}

// 同一形态但用户手里有固定分组钉：钉子撑组，旧格式行到期不改组。
func TestLegacySubscriptionExpiryKeepsPinnedGroup(t *testing.T) {
	previousDefault := common.DefaultUserGroup
	common.DefaultUserGroup = "tier0"
	t.Cleanup(func() { common.DefaultUserGroup = previousDefault })

	anchorTestEnv(t, `{"tier0":10,"tier1":11,"v2":30}`)
	seedGPUser(t, 9202, "tier1")
	_, err := PinUserGroupTx(DB, 9202, "v2", GroupPinSourceAdmin, "", 1)
	require.NoError(t, err)
	require.Equal(t, "v2", gpUserGroup(t, 9202))
	now := GetDBTimestamp()
	require.NoError(t, DB.Create(&UserSubscription{
		UserId: 9202, PlanId: 998, StartTime: now - 100, EndTime: now - 1,
		Status: "active", Source: "order",
	}).Error)

	_, err = LazyExpireUserSubscriptions(9202)
	require.NoError(t, err)
	assert.Equal(t, "v2", gpUserGroup(t, 9202), "分组钉撑着时不得回落")
}
