// @muw-owned
package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupChannelAccountTestDB(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Account{}, &Channel{}, &Ability{}, &ChannelModelSetting{}, &ChannelAccount{}))
	for _, model := range []any{&ChannelAccount{}, &Channel{}, &Account{}, &Ability{}, &ChannelModelSetting{}} {
		require.NoError(t, DB.Where("1 = 1").Delete(model).Error)
	}
}

func newTestAccount(t *testing.T, name string) *Account {
	t.Helper()
	acc := &Account{
		Name:        name,
		Type:        1,
		Status:      common.ChannelStatusEnabled,
		Key:         "sk-" + name,
		CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(acc).Error)
	return acc
}

// BindChannelAccountWithDB 必须幂等：重复绑定只更新轮询顺序，不产生第二条记录。
func TestBindChannelAccountIdempotent(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "c1", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	acc := newTestAccount(t, "a1")

	require.NoError(t, BindChannelAccountWithDB(DB, ch.Id, acc.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, ch.Id, acc.Id, 3))

	var count int64
	require.NoError(t, DB.Model(&ChannelAccount{}).Where("channel_id = ?", ch.Id).Count(&count).Error)
	assert.EqualValues(t, 1, count)

	bindings, err := GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, 3, bindings[0].AccountOrder)
	assert.True(t, bindings[0].Enabled)
}

// ReplaceChannelAccountBindings：新增/重排/删除三件事，且保留已有绑定的 enabled 状态。
func TestReplaceChannelAccountBindings(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "c1", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	a1 := newTestAccount(t, "a1")
	a2 := newTestAccount(t, "a2")
	a3 := newTestAccount(t, "a3")

	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a1.Id, a2.Id}))
	// 渠道内停用 a2（(渠道,账户) 维度状态，重排时必须保住）
	require.NoError(t, DB.Model(&ChannelAccount{}).
		Where("channel_id = ? AND account_id = ?", ch.Id, a2.Id).Update("enabled", false).Error)

	// 重排成 a2, a1 并新增 a3（顺序即轮询顺序）
	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a2.Id, a1.Id, a3.Id}))

	bindings, err := GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 3)
	assert.Equal(t, []int{a2.Id, a1.Id, a3.Id}, []int{bindings[0].AccountId, bindings[1].AccountId, bindings[2].AccountId})
	assert.False(t, bindings[0].Enabled, "停用状态必须保留")
	assert.True(t, bindings[1].Enabled)
	assert.Equal(t, []int{0, 1, 2}, []int{bindings[0].AccountOrder, bindings[1].AccountOrder, bindings[2].AccountOrder})

	// 删掉 a1
	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a2.Id, a3.Id}))
	bindings, err = GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 2)
	assert.Equal(t, []int{a2.Id, a3.Id}, []int{bindings[0].AccountId, bindings[1].AccountId})
}

// 主账户解析：跳过渠道内停用的账户、跳过全局禁用的账户，顺序按 account_order。
func TestPrimaryBoundAccountIdSkipsDisabled(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "c1", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	a1 := newTestAccount(t, "a1")
	a2 := newTestAccount(t, "a2")
	a3 := newTestAccount(t, "a3")

	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a1.Id, a2.Id, a3.Id}))

	id, err := GetPrimaryBoundAccountId(ch.Id)
	require.NoError(t, err)
	assert.Equal(t, a1.Id, id)

	// 渠道内停用 a1 → 轮到 a2
	require.NoError(t, DB.Model(&ChannelAccount{}).
		Where("channel_id = ? AND account_id = ?", ch.Id, a1.Id).Update("enabled", false).Error)
	id, err = GetPrimaryBoundAccountId(ch.Id)
	require.NoError(t, err)
	assert.Equal(t, a2.Id, id)

	// a2 全局禁用 → 轮到 a3
	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a2.Id).Update("status", common.ChannelStatusManuallyDisabled).Error)
	id, err = GetPrimaryBoundAccountId(ch.Id)
	require.NoError(t, err)
	assert.Equal(t, a3.Id, id)

	// 全部不可用 → 回落到 channels.account_id（迁移过渡期的兜底）
	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a3.Id).Update("status", common.ChannelStatusManuallyDisabled).Error)
	require.NoError(t, DB.Model(&Channel{}).Where("id = ?", ch.Id).Update("account_id", a3.Id).Error)
	id, err = GetPrimaryBoundAccountId(ch.Id)
	require.NoError(t, err)
	assert.Equal(t, a3.Id, id)
}

// 存量回填：channels.account_id → 一条 order=0 的绑定，幂等。
func TestEnsureChannelAccountBindingsBackfill(t *testing.T) {
	setupChannelAccountTestDB(t)
	acc := newTestAccount(t, "legacy")
	ch := &Channel{Name: "c-legacy", Key: "k", Status: common.ChannelStatusEnabled, AccountId: acc.Id}
	require.NoError(t, DB.Create(ch).Error)

	require.NoError(t, ensureChannelAccountBindings(DB))
	bindings, err := GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, acc.Id, bindings[0].AccountId)
	assert.True(t, bindings[0].Enabled)

	// 幂等：再跑一次不新增
	require.NoError(t, ensureChannelAccountBindings(DB))
	bindings, err = GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	assert.Len(t, bindings, 1)
}

// 双写收敛：无绑定→建；单绑定换账户→替换（保留 order/enabled）；多绑定→不动作。
func TestSyncPrimaryBindingFromChannelColumn(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "c1", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	a1 := newTestAccount(t, "a1")
	a2 := newTestAccount(t, "a2")
	a3 := newTestAccount(t, "a3")

	// ① 无绑定 → 建
	require.NoError(t, syncPrimaryBindingFromChannelColumn(ch.Id, a1.Id))
	bindings, err := GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, a1.Id, bindings[0].AccountId)

	// ② 单绑定换账户 → 替换，保留 enabled=false
	require.NoError(t, DB.Model(&ChannelAccount{}).Where("channel_id = ?", ch.Id).Update("enabled", false).Error)
	require.NoError(t, syncPrimaryBindingFromChannelColumn(ch.Id, a2.Id))
	bindings, err = GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	assert.Equal(t, a2.Id, bindings[0].AccountId)
	assert.False(t, bindings[0].Enabled)

	// ③ 多绑定 → 不动（多账户配置不能被单值列误删）
	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a2.Id, a3.Id}))
	require.NoError(t, syncPrimaryBindingFromChannelColumn(ch.Id, a1.Id))
	bindings, err = GetChannelAccountBindings(ch.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 2)
	assert.Equal(t, []int{a2.Id, a3.Id}, []int{bindings[0].AccountId, bindings[1].AccountId})
}

// 反查：账户被哪些渠道引用（换绑/删除确认视图数据源）。
func TestGetChannelsBoundToAccount(t *testing.T) {
	setupChannelAccountTestDB(t)
	acc := newTestAccount(t, "shared")
	c1 := &Channel{Name: "c1", Key: "k", Status: common.ChannelStatusEnabled}
	c2 := &Channel{Name: "c2", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(c1).Error)
	require.NoError(t, DB.Create(c2).Error)

	require.NoError(t, BindChannelAccountWithDB(DB, c1.Id, acc.Id, 0))
	require.NoError(t, BindChannelAccountWithDB(DB, c2.Id, acc.Id, 0))

	channels, err := GetChannelsBoundToAccount(acc.Id)
	require.NoError(t, err)
	require.Len(t, channels, 2)
	assert.Equal(t, []int{c1.Id, c2.Id}, []int{channels[0].Id, channels[1].Id})

	count, err := CountChannelsBoundToAccount(acc.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 2, count)
}

// 多账户轮询：绑两个账户时轮询在两个账户之间接力（用法对齐多 key）；
// 账户被全局禁用/账户内 key 全废时自动跳过；全不可用才报"无可用 key"。
func TestMultiAccountRotationSkipsUnavailable(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "multi", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	a1 := newTestAccount(t, "rotate-a1")
	a2 := newTestAccount(t, "rotate-a2")

	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a1.Id, a2.Id}))
	ch.loadBoundAccounts()
	require.Len(t, ch.BoundAccounts, 2)

	key1, _, err1 := ch.GetNextEnabledKey()
	key2, _, err2 := ch.GetNextEnabledKey()
	require.Nil(t, err1)
	require.Nil(t, err2)
	assert.Equal(t, "sk-rotate-a1", key1)
	assert.Equal(t, "sk-rotate-a2", key2, "第二次应轮到第二个账户")
	key3, _, _ := ch.GetNextEnabledKey()
	assert.Equal(t, "sk-rotate-a1", key3, "第三次回到第一个账户")

	// a1 全局禁用 → 始终落到 a2
	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a1.Id).Update("status", common.ChannelStatusAutoDisabled).Error)
	ch.loadBoundAccounts()
	require.Len(t, ch.BoundAccounts, 2, "挂载包含全部启用绑定，账户级可用性在选路时判定")
	for i := 0; i < 3; i++ {
		keyLoop, _, apiErrLoop := ch.GetNextEnabledKey()
		require.Nil(t, apiErrLoop)
		assert.Equal(t, "sk-rotate-a2", keyLoop)
	}

	// a2 也禁用 → 无可用 key（调用方据此处置渠道）
	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a2.Id).Update("status", common.ChannelStatusAutoDisabled).Error)
	ch.loadBoundAccounts()
	_, _, apiErr := ch.GetNextEnabledKey()
	require.NotNil(t, apiErr, "绑定的账户全不可用时应报无可用 key")
	assert.Equal(t, types.ErrorCodeChannelNoAvailableKey, apiErr.GetErrorCode())

	// 渠道内停用 a2（绑定 enabled=false）→ 只剩 a1；a1 恢复后应正常取到 key
	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a1.Id).Update("status", common.ChannelStatusEnabled).Error)
	require.NoError(t, DB.Model(&ChannelAccount{}).
		Where("channel_id = ? AND account_id = ?", ch.Id, a2.Id).Update("enabled", false).Error)
	ch.loadBoundAccounts()
	require.Len(t, ch.BoundAccounts, 1)
	keyTail, _, apiErrTail := ch.GetNextEnabledKey()
	require.Nil(t, apiErrTail)
	assert.Equal(t, "sk-rotate-a1", keyTail)
}

// 渠道可用账户判定（套餐自动启停"是否连渠道一起禁"的依据）。
func TestHasUsableBoundAccount(t *testing.T) {
	setupChannelAccountTestDB(t)
	ch := &Channel{Name: "usable", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(ch).Error)
	a1 := newTestAccount(t, "u1")
	a2 := newTestAccount(t, "u2")
	require.NoError(t, ReplaceChannelAccountBindings(ch.Id, []int{a1.Id, a2.Id}))

	usable, err := HasUsableBoundAccount(ch.Id)
	require.NoError(t, err)
	assert.True(t, usable)

	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a1.Id).Update("status", common.ChannelStatusAutoDisabled).Error)
	usable, err = HasUsableBoundAccount(ch.Id)
	require.NoError(t, err)
	assert.True(t, usable, "还有第二个账户可用")

	require.NoError(t, DB.Model(&Account{}).Where("id = ?", a2.Id).Update("status", common.ChannelStatusAutoDisabled).Error)
	usable, err = HasUsableBoundAccount(ch.Id)
	require.NoError(t, err)
	assert.False(t, usable, "绑定的账户全不可用")
}

// 允许空密钥的渠道（OpenCode Zen 免费套餐）挂上"空 key 账户"后必须还能选到 key——
// 空 key 是合法凭证，不能被当成"没可用 key"跳过（否则一启用就报 no available account keys）。
func TestGetNextKeyAcrossAccountsAllowsEmptyKeyForOpenCodeZen(t *testing.T) {
	setupChannelAccountTestDB(t)
	acc := &Account{
		Name:        "zen-free",
		Type:        constant.ChannelTypeOpenCodeZen,
		Status:      common.ChannelStatusEnabled,
		Key:         "",
		CreatedTime: common.GetTimestamp(),
	}
	ch := &Channel{
		Id:            101,
		Name:          "zen",
		Type:          constant.ChannelTypeOpenCodeZen,
		Status:        common.ChannelStatusEnabled,
		BoundAccounts: []*Account{acc},
	}
	key, _, account, apiErr := ch.getNextKeyAcrossAccounts()
	require.Nil(t, apiErr, "空密钥渠道不该报 no available account keys")
	assert.Equal(t, "", key)
	assert.Same(t, acc, account, "选中 key 的账户要一起返回，日志才能显示打到了哪个账户")
}

// 其它类型仍然跳过空 key（空 key 会被上游拒绝，等同于"没有可用 key"）。
func TestGetNextKeyAcrossAccountsSkipsEmptyKeyForOtherTypes(t *testing.T) {
	setupChannelAccountTestDB(t)
	acc := &Account{
		Name:        "oai-empty",
		Type:        constant.ChannelTypeOpenAI,
		Status:      common.ChannelStatusEnabled,
		Key:         "",
		CreatedTime: common.GetTimestamp(),
	}
	ch := &Channel{
		Id:            102,
		Name:          "oai",
		Type:          constant.ChannelTypeOpenAI,
		Status:        common.ChannelStatusEnabled,
		BoundAccounts: []*Account{acc},
	}
	_, _, _, apiErr := ch.getNextKeyAcrossAccounts()
	require.NotNil(t, apiErr)
}

// 账户分配方式 = random 时，多账户之间随机挑（抽样里每个账户都该出现）；
// 缺省/顺序时保持原有游标语义（连续调用轮过所有可用账户）。
func TestGetNextKeyAcrossAccountsRandomModeHitsEveryAccount(t *testing.T) {
	a1 := &Account{Id: 11, Name: "a1", Status: common.ChannelStatusEnabled, Key: "k1"}
	a2 := &Account{Id: 12, Name: "a2", Status: common.ChannelStatusEnabled, Key: "k2"}
	ch := &Channel{Id: 201, Name: "rand", Status: common.ChannelStatusEnabled, BoundAccounts: []*Account{a1, a2}}

	wantKey := map[int]string{11: "k1", 12: "k2"}

	ch.AccountMode = constant.MultiKeyModeRandom
	seen := map[string]int{}
	for i := 0; i < 40; i++ {
		key, _, account, apiErr := ch.getNextKeyAcrossAccounts()
		require.Nil(t, apiErr)
		require.NotNil(t, account)
		assert.Equal(t, wantKey[account.Id], key, "key 必须属于一起返回的那个账户")
		seen[key]++
	}
	assert.Len(t, seen, 2, "随机模式下两个账户都该被选中：%v", seen)

	ch.AccountMode = constant.MultiKeyModePolling
	seen = map[string]int{}
	for i := 0; i < 2; i++ {
		key, _, account, apiErr := ch.getNextKeyAcrossAccounts()
		require.Nil(t, apiErr)
		require.NotNil(t, account)
		assert.Equal(t, wantKey[account.Id], key, "key 必须属于一起返回的那个账户")
		seen[key]++
	}
	assert.Len(t, seen, 2, "顺序模式两连击应轮过两个账户：%v", seen)
}

// 选路要一并给出账户身份（日志详情显示"打到了哪个账户"靠它）：绑定账户走账户层，
// legacy 单账户走渠道的 account，纯渠道自身 key 列没有账户可记。
func TestGetNextEnabledKeyWithAccountResolvesAccountIdentity(t *testing.T) {
	t.Run("渠道自身 key 列", func(t *testing.T) {
		ch := &Channel{Id: 301, Key: "sk-own", Status: common.ChannelStatusEnabled}
		key, index, account, apiErr := ch.GetNextEnabledKeyWithAccount()
		require.Nil(t, apiErr)
		assert.Equal(t, "sk-own", key)
		assert.Equal(t, 0, index)
		assert.Nil(t, account, "没有账户的渠道不该凭空造一个账户身份")
	})

	t.Run("legacy 单账户", func(t *testing.T) {
		acc := &Account{Id: 41, Name: "legacy", Status: common.ChannelStatusEnabled, Key: "sk-legacy"}
		ch := &Channel{Id: 302, Status: common.ChannelStatusEnabled, Account: acc}
		key, _, account, apiErr := ch.GetNextEnabledKeyWithAccount()
		require.Nil(t, apiErr)
		assert.Equal(t, "sk-legacy", key)
		require.NotNil(t, account)
		assert.Equal(t, 41, account.Id)
		assert.Equal(t, "legacy", account.Name)
	})

	t.Run("绑定账户", func(t *testing.T) {
		acc := &Account{Id: 51, Name: "bound", Status: common.ChannelStatusEnabled, Key: "sk-bound"}
		ch := &Channel{Id: 303, Status: common.ChannelStatusEnabled, BoundAccounts: []*Account{acc}}
		key, _, account, apiErr := ch.GetNextEnabledKeyWithAccount()
		require.Nil(t, apiErr)
		assert.Equal(t, "sk-bound", key)
		require.NotNil(t, account)
		assert.Equal(t, 51, account.Id)
	})
}

// 列表/抽屉用的绑定视图要带上账户自己的多 key 情况（key 总数与启用数）。
func TestBoundAccountViewsCarryKeyStats(t *testing.T) {
	acc := &Account{Id: 21, Name: "mk", Status: common.ChannelStatusEnabled, Key: "k1\nk2\nk3"}
	acc.ChannelInfo = ChannelInfo{
		IsMultiKey:         true,
		MultiKeySize:       3,
		MultiKeyStatusList: map[int]int{1: common.ChannelStatusManuallyDisabled},
	}
	views := buildBoundAccountViews(
		[]*ChannelAccount{{ChannelId: 1, AccountId: 21, Enabled: true}},
		map[int]*Account{21: acc},
	)
	require.Len(t, views, 1)
	assert.True(t, views[0].IsMultiKey)
	assert.Equal(t, 3, views[0].KeyTotal)
	assert.Equal(t, 2, views[0].KeyEnabled, "第 2 把 key 被停用")
}

// CopyChannelAccountBindings：复制渠道时按原轮询顺序与渠道内启停复制全部绑定；
// 目标渠道已有的单条绑定（Insert 按 account_id 写的那条）必须被覆盖成源渠道的集合。
func TestCopyChannelAccountBindings(t *testing.T) {
	setupChannelAccountTestDB(t)
	src := &Channel{Name: "src", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(src).Error)
	dst := &Channel{Name: "dst", Key: "", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(dst).Error)

	a1 := newTestAccount(t, "a1")
	a2 := newTestAccount(t, "a2")
	a3 := newTestAccount(t, "a3")

	require.NoError(t, ReplaceChannelAccountBindingsWithSpecs(src.Id, []BindingSpec{
		{AccountID: a1.Id, Enabled: true},
		{AccountID: a2.Id, Enabled: false},
		{AccountID: a3.Id, Enabled: true},
	}))
	// 模拟 Insert 给复制出来的渠道只写了一条主账户绑定
	require.NoError(t, BindChannelAccountWithDB(DB, dst.Id, a2.Id, 0))

	copied, err := CopyChannelAccountBindings(src.Id, dst.Id)
	require.NoError(t, err)
	assert.Equal(t, 3, copied)

	bindings, err := GetChannelAccountBindings(dst.Id)
	require.NoError(t, err)
	require.Len(t, bindings, 3)
	for i, want := range []int{a1.Id, a2.Id, a3.Id} {
		assert.Equal(t, want, bindings[i].AccountId, "binding %d", i)
		assert.Equal(t, i, bindings[i].AccountOrder, "binding %d order", i)
	}
	assert.True(t, bindings[0].Enabled)
	assert.False(t, bindings[1].Enabled, "渠道内停用状态要跟着复制")
	assert.True(t, bindings[2].Enabled)

	// 源渠道是 legacy 单账户（没有绑定行）时是 no-op，不动目标渠道已有绑定。
	legacy := &Channel{Name: "legacy", Key: "k", Status: common.ChannelStatusEnabled}
	require.NoError(t, DB.Create(legacy).Error)
	copied, err = CopyChannelAccountBindings(legacy.Id, dst.Id)
	require.NoError(t, err)
	assert.Equal(t, 0, copied)
	bindings, err = GetChannelAccountBindings(dst.Id)
	require.NoError(t, err)
	assert.Len(t, bindings, 3)
}
