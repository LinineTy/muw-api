// @muw-owned
package controller

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/model"
)

// 补签不能算进"当日领取"：领取视图的 count/quota 只统计真正的领取，补签单独计数并归到
// 它补的那一天。否则补签当天会被前端当成"今天已领取"，当天还没领的额度领不到（按钮置灰）。
func TestAggregateQuotaDaysKeepsMakeupOutOfClaimCount(t *testing.T) {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), 15, 12, 0, 0, 0, time.Local)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Unix()
	end := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.Local).Unix()
	yesterday := day.AddDate(0, 0, -1)

	rows := []model.QuotaClaimRecord{
		{Kind: model.QuotaRecordKindClaim, Quota: 500, ClaimedAt: day.Unix()},
		{Kind: model.QuotaRecordKindCheckin, ClaimedAt: day.Unix()},
		// 今天用一张补签卡把昨天补上
		{Kind: model.QuotaRecordKindMakeup, ForDate: yesterday.Format("2006-01-02"), ClaimedAt: day.Unix()},
	}

	byDate := map[string]gin.H{}
	for _, row := range aggregateQuotaDays(rows, start, end) {
		byDate[row["date"].(string)] = row
	}

	today := byDate[day.Format("2006-01-02")]
	require.Equal(t, 1, today["count"], "只有真正的领取算一次")
	require.Equal(t, 500, today["quota"])
	require.Equal(t, 1, today["checkin_count"])
	require.Equal(t, 0, today["makeup_count"], "补签不该登记在操作日")

	repaired := byDate[yesterday.Format("2006-01-02")]
	require.Equal(t, 0, repaired["count"], "补签不能算成那天的领取")
	require.Equal(t, 1, repaired["makeup_count"])
}

// 以后新增的记录类型不许靠 default 分支悄悄变成"已领取"。
func TestAggregateQuotaDaysIgnoresUnknownKind(t *testing.T) {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), 15, 12, 0, 0, 0, time.Local)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Unix()
	end := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.Local).Unix()

	rows := []model.QuotaClaimRecord{
		{Kind: "future_kind", Quota: 999, ClaimedAt: day.Unix()},
	}

	got := aggregateQuotaDays(rows, start, end)
	require.Len(t, got, 1, "日历仍要知道这一天有记录")
	require.Equal(t, 0, got[0]["count"], "未知类型不算一次领取")
	require.Equal(t, 0, got[0]["quota"], "未知类型不该把金额算进当天领取")
}

// 补的是本窗口之外（上个月）时归到操作日：日历里仍能看到那天有记录，但同样不算领取。
func TestAggregateQuotaDaysKeepsOutOfMonthMakeupOnOperationDay(t *testing.T) {
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), 15, 12, 0, 0, 0, time.Local)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Unix()
	end := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.Local).Unix()

	rows := []model.QuotaClaimRecord{
		{Kind: model.QuotaRecordKindMakeup, ForDate: "2000-01-01", ClaimedAt: day.Unix()},
	}

	got := aggregateQuotaDays(rows, start, end)
	require.Len(t, got, 1)
	require.Equal(t, day.Format("2006-01-02"), got[0]["date"])
	require.Equal(t, 1, got[0]["makeup_count"])
	require.Equal(t, 0, got[0]["count"])
}
