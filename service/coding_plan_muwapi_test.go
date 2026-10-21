package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 自家站 /api/subscription/self 的响应样本:两个有上限的窗口(1 天 / 12 个月)+ 一个
// 不限量窗口(5 小时,limit=0),window_state 按 idx 对齐,第二个窗口还没记录过重置时刻。
const muwAPISelfSample = `{
  "success": true,
  "message": "",
  "data": {
    "billing_preference": "subscription",
    "max_simultaneous": 3,
    "subscriptions": [
      {
        "subscription": {
          "id": 12,
          "user_id": 1,
          "plan_id": 3,
          "status": "active",
          "start_time": 1789000000,
          "end_time": 1810000000,
          "window_state": "[{\"idx\":0,\"cycle_used\":1200000,\"cycle_start_at\":1789000000,\"next_reset_at\":1789086400},{\"idx\":1,\"cycle_used\":3000000,\"cycle_start_at\":1789000000,\"next_reset_at\":0}]"
        },
        "plan": {
          "id": 3,
          "title": "Pro 包月",
          "reset_windows": "[{\"unit\":\"day\",\"value\":1,\"limit\":5000000},{\"unit\":\"month\",\"value\":12,\"limit\":50000000},{\"unit\":\"hour\",\"value\":5,\"limit\":0}]"
        }
      }
    ]
  }
}`

// 窗口个数/时长/封顶都由套餐决定:有几个有上限的窗口就出几个 tier,名字是时长本身。
func TestMuwAPIQuotaFromBodyWindows(t *testing.T) {
	quota := muwAPIQuotaFromBody([]byte(muwAPISelfSample))
	require.True(t, quota.Success, quota.Error)
	assert.Equal(t, "Pro 包月", quota.Level)
	require.Len(t, quota.Tiers, 2)

	day := quota.Tiers[0]
	assert.Equal(t, "1d", day.Name)
	// 窗口时长与「数值是原始 quota」的标记要带出去:前端据此渲染「1 天」并按站点口径折金额。
	assert.Equal(t, "day", day.WindowUnit)
	assert.Equal(t, 1, day.WindowValue)
	assert.True(t, day.QuotaUnits)
	assert.InDelta(t, 5000000, day.Limit, 0.001)
	assert.InDelta(t, 1200000, day.Used, 0.001)
	assert.InDelta(t, 3800000, day.Remaining, 0.001)
	assert.InDelta(t, 24, day.Utilization, 0.001)
	require.NotNil(t, day.ResetsAt)
	assert.Equal(t, time.Unix(1789086400, 0).UTC().Format(time.RFC3339), *day.ResetsAt)

	month := quota.Tiers[1]
	assert.Equal(t, "12mo", month.Name)
	assert.Equal(t, "month", month.WindowUnit)
	assert.Equal(t, 12, month.WindowValue)
	assert.InDelta(t, 50000000, month.Limit, 0.001)
	assert.InDelta(t, 3000000, month.Used, 0.001)
	assert.InDelta(t, 6, month.Utilization, 0.001)
	assert.Nil(t, month.ResetsAt, "next_reset_at=0 表示封顶态/未武装,不给重置时间")
}

// 没有生效中的套餐时给确定性失败,不能当成 0% 已用。
func TestMuwAPIQuotaNoSubscription(t *testing.T) {
	quota := muwAPIQuotaFromBody([]byte(`{"success":true,"data":{"subscriptions":[]}}`))
	assert.False(t, quota.Success)
	assert.Contains(t, quota.Error, "no active subscription")
	assert.Equal(t, -1.0, CodingPlanEffectiveUtilization(quota))
}

// 套餐被删(subscription.plan 省略)时要明说,而不是给个空卡片。
func TestMuwAPIQuotaWithoutPlanSnapshot(t *testing.T) {
	quota := muwAPIQuotaFromBody([]byte(`{"success":true,"data":{"subscriptions":[{"subscription":{"status":"active","window_state":"[]"}}]}}`))
	assert.False(t, quota.Success)
	assert.Contains(t, quota.Error, "plan snapshot")
}

// 全部窗口都不限量(limit=0)时:tiers 为空 ⇒ 自动启停视为不可信(-1),本轮不动状态。
func TestMuwAPIQuotaUnlimitedWindowsOnly(t *testing.T) {
	body := `{"success":true,"data":{"subscriptions":[{"subscription":{"status":"active","window_state":""},"plan":{"title":"无限","reset_windows":"[{\"unit\":\"day\",\"value\":1,\"limit\":0}]"}}]}}`
	quota := muwAPIQuotaFromBody([]byte(body))
	require.True(t, quota.Success, quota.Error)
	assert.Empty(t, quota.Tiers)
	assert.Equal(t, -1.0, CodingPlanEffectiveUtilization(quota))
}

// 用超了也不给负余量 / 超 100% 的百分比。
func TestMuwAPIQuotaOverLimit(t *testing.T) {
	body := `{"success":true,"data":{"subscriptions":[{"subscription":{"status":"active","window_state":"[{\"idx\":0,\"cycle_used\":9000000}]"},"plan":{"title":"Pro","reset_windows":"[{\"unit\":\"week\",\"value\":2,\"limit\":5000000}]"}}]}}`
	quota := muwAPIQuotaFromBody([]byte(body))
	require.True(t, quota.Success, quota.Error)
	require.Len(t, quota.Tiers, 1)
	assert.Equal(t, "2w", quota.Tiers[0].Name)
	assert.InDelta(t, 0, quota.Tiers[0].Remaining, 0.001)
	assert.InDelta(t, 100, quota.Tiers[0].Utilization, 0.001)
}

// 封顶窗口:next_reset_at=0 且 cycle_start_at>0(窗口长于剩余有效期,订阅内不再重置)。
// 这种窗口要给 is_cap,前端据此显示「总上限」而不是「12 个月 + 重置 —」;
// 从未武装(start/next 都是 0)的窗口不算封顶。
func TestMuwAPIQuotaCapWindow(t *testing.T) {
	body := `{"success":true,"data":{"subscriptions":[{"subscription":{"status":"active","window_state":"[{\"idx\":0,\"cycle_used\":96621689,\"cycle_start_at\":1792500000,\"next_reset_at\":0},{\"idx\":1,\"cycle_used\":0}]"},"plan":{"title":"Nebula","reset_windows":"[{\"unit\":\"month\",\"value\":12,\"limit\":120000000},{\"unit\":\"day\",\"value\":1,\"limit\":100}]"}}]}}`
	quota := muwAPIQuotaFromBody([]byte(body))
	require.True(t, quota.Success, quota.Error)
	require.Len(t, quota.Tiers, 2)

	cap := quota.Tiers[0]
	assert.True(t, cap.IsCap, "next_reset_at=0 且已武装应为封顶窗口")
	assert.Nil(t, cap.ResetsAt)
	assert.InDelta(t, 120000000, cap.Limit, 0.001)
	assert.InDelta(t, 96621689, cap.Used, 0.001)
	assert.InDelta(t, 80.518, cap.Utilization, 0.01)

	never := quota.Tiers[1]
	assert.False(t, never.IsCap, "从未武装的窗口不是封顶")
	assert.Nil(t, never.ResetsAt)
}

// base_url 允许带 /v1 之类的路径,只取 origin;空值/非法值给明确错误。
func TestMuwAPIOrigin(t *testing.T) {
	origin, err := muwAPIOrigin("https://api.example.com/v1/")
	require.NoError(t, err)
	assert.Equal(t, "https://api.example.com", origin)

	if _, err := muwAPIOrigin("  "); err == nil {
		t.Fatal("empty base_url should fail")
	}
	if _, err := muwAPIOrigin("api.example.com"); err == nil {
		t.Fatal("scheme-less base_url should fail")
	}
}

// 自家站必须是已知 provider,否则账户保存后会被 Resolve 拒绝。
func TestMuwAPIProviderIsKnown(t *testing.T) {
	assert.True(t, IsKnownCodingPlanProvider(string(CodingPlanProviderMuwAPI)))
}
