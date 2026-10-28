// @muw-owned
package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 钉子档位判定：**只看钉子层** —— 有钉与现钉比，无钉不判。
// 四条口径必须钉死：
//   - 无钉：买任何一档都放行（不会降级，PinUserGroupTx 只在钉组 ≥ 当前组时改组）；
//   - 高于现钉：放行；
//   - 同档不同组：放行并标记 SameTierSwitch（换的是用户组，不是档位），前端二次确认；
//   - 同档同组 / 低于现钉：拦。
//
// 组优先级未配置时一律不判，不能把 legacy 的 0/0 误伤成"任何钉都不能买"。
func TestEvaluateGroupPinTier(t *testing.T) {
	truncateTables(t)
	require.NoError(t, SetSubscriptionGroupPrioritiesFromJSON(`{"v1":10,"v1b":10,"v2":20,"v3":30}`))
	t.Cleanup(func() { _ = SetSubscriptionGroupPrioritiesFromJSON(`{}`) })

	now := GetDBTimestamp()
	// 组 v3（由订阅撑起来），手上没有钉。
	require.NoError(t, DB.Create(&User{
		Id: 9201, Username: "pin-tier", DisplayName: "pin", Status: 1, Group: "v3", AffCode: "aff9201",
	}).Error)
	// 手上有一枚 v1 钉，组被订阅撑到 v3。
	require.NoError(t, DB.Create(&User{
		Id: 9202, Username: "pin-holder", DisplayName: "pin2", Status: 1, Group: "v3", AffCode: "aff9202",
	}).Error)
	require.NoError(t, DB.Create(&GroupPin{
		UserId: 9202, Group: "v1", Status: GroupPinStatusActive, Source: GroupPinSourcePurchase, CreatedAt: now,
	}).Error)

	product := func(group string) *GroupPinProduct {
		return &GroupPinProduct{Title: "pin-" + group, Group: group, Enabled: true}
	}
	eval := func(userId int, group string) *GroupPinTierVerdict {
		t.Helper()
		verdict, err := EvaluateGroupPinTier(userId, product(group))
		require.NoError(t, err)
		return verdict
	}

	// 无钉：低于当前组也放行 —— 钉子层没有基准，且买低档不会降级。
	for _, group := range []string{"v1", "v2", "v3"} {
		verdict := eval(9201, group)
		assert.False(t, verdict.Blocked, "无钉时买 %s 不应拦", group)
		assert.False(t, verdict.SameTierSwitch, "无钉时买 %s 不应要求二次确认", group)
	}

	// 有钉：1 钉 + 3 订阅买 2 钉属于钉升级，放行且无需确认。
	upgrade := eval(9202, "v2")
	assert.False(t, upgrade.Blocked)
	assert.False(t, upgrade.SameTierSwitch)

	// 有钉：高于现钉即可买。
	assert.False(t, eval(9202, "v3").Blocked)

	// 有钉：同档同组 = 重复买那枚钉，拦。
	repeat := eval(9202, "v1")
	assert.True(t, repeat.Blocked, "重复买同一枚钉应拦")
	assert.Equal(t, "已持有该固定分组，无需重复购买", repeat.Reason)

	// 有钉：同档不同组 = 换用户组（各自挂不同的模型池），放行但要确认。
	tierSwitch := eval(9202, "v1b")
	assert.False(t, tierSwitch.Blocked, "同档不同组应放行")
	assert.True(t, tierSwitch.SameTierSwitch, "同档不同组必须标记二次确认")

	// 未配置优先级：整套阶梯关闭，不判也不弹确认。
	require.NoError(t, SetSubscriptionGroupPrioritiesFromJSON(`{}`))
	legacy := eval(9202, "v1")
	assert.False(t, legacy.Blocked, "组优先级未配置时必须放行")
	assert.False(t, legacy.SameTierSwitch, "未配置时不应弹二次确认")
}
