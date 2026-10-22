package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int { return &v }

// 分位数用最近秩法：p50 取中位、p95 取靠尾那一档，不用平均值。
func TestBuildModelHealthOverviewPercentiles(t *testing.T) {
	records := []ChannelTestRecord{
		{Id: 1, ChannelId: 1, ModelName: "m", Success: true, ResponseTime: 100, Source: ChannelTestSourceUser, CreatedAt: 1000},
		{Id: 2, ChannelId: 1, ModelName: "m", Success: true, ResponseTime: 200, Source: ChannelTestSourceUser, CreatedAt: 1060},
		{Id: 3, ChannelId: 1, ModelName: "m", Success: true, ResponseTime: 300, Source: ChannelTestSourceUser, CreatedAt: 1120},
		{Id: 4, ChannelId: 1, ModelName: "m", Success: true, ResponseTime: 400, Source: ChannelTestSourceUser, CreatedAt: 1180},
		{Id: 5, ChannelId: 1, ModelName: "m", Success: true, ResponseTime: 20000, Source: ChannelTestSourceUser, CreatedAt: 1240},
	}

	overview := BuildModelHealthOverview("m", records, 0, 0, 0)

	require.Equal(t, 5, overview.RequestCount)
	require.Equal(t, 5, overview.LatencySamples)
	require.Equal(t, 300, overview.LatencyP50, "p50 取中间那一档，不被 20s 长尾带走")
	require.Equal(t, 20000, overview.LatencyP95)
}

// client 错误不进分母、审核拦截算成功——与健康页卡片同一口径。
func TestBuildModelHealthOverviewSuccessRateUsesHealthSemantics(t *testing.T) {
	records := []ChannelTestRecord{
		{Success: true, ResponseTime: 100},
		{Success: false, ErrorKind: ErrorKindClient},
		{Success: false, ErrorKind: ErrorKindModeration},
		{Success: false, ErrorKind: ErrorKindUpstream},
	}

	overview := BuildModelHealthOverview("m", records, 0, 0, 0)

	require.Equal(t, 4, overview.RequestCount)
	require.Equal(t, 1, overview.ClientErrorCount)
	require.Equal(t, 1, overview.ModerationCount)
	require.Equal(t, 1, overview.UpstreamErrorCount)
	// 分母 = 4 - 1(client) = 3；分子 = 1 成功 + 1 审核拦截 = 2 ⇒ 66.7%
	require.InDelta(t, 66.7, overview.SuccessRate, 0.05)
}

// 只有"流式 + 有首字 + 有 token 数 + 生成耗时为正值"的样本才算 t/s；
// 非流式与缺 token 的样本只进延迟、不进速度。
func TestBuildModelHealthOverviewTpsOnlyCountsStreamSamples(t *testing.T) {
	records := []ChannelTestRecord{
		// 流式：1000ms 首字，4000ms 总耗时 ⇒ 生成 3s、输出 300 token ⇒ 100 t/s
		{Success: true, ResponseTime: 4000, TtftMs: intPtr(1000), OutputTokens: intPtr(300)},
		// 流式：生成 1s、输出 50 token ⇒ 50 t/s
		{Success: true, ResponseTime: 2000, TtftMs: intPtr(1000), OutputTokens: intPtr(50)},
		// 非流式（无首字）：不进 t/s
		{Success: true, ResponseTime: 5000, OutputTokens: intPtr(900)},
		// 失败样本：不进任何性能统计
		{Success: false, ResponseTime: 100, ErrorKind: ErrorKindUpstream, TtftMs: intPtr(50), OutputTokens: intPtr(10)},
	}

	overview := BuildModelHealthOverview("m", records, 0, 0, 0)

	require.Equal(t, 3, overview.LatencySamples)
	require.Equal(t, 2, overview.TtftSamples)
	require.Equal(t, 2, overview.TpsSamples)
	// 聚合比 = (300+50) / (3s+1s) = 87.5 t/s，而不是两次速度的平均
	require.InDelta(t, 87.5, overview.Tps, 0.05)
}

// 老数据（两列都是 NULL）不能算出 0 t/s / 0ms 首字，只能算"没有样本"。
func TestBuildModelHealthOverviewLegacyRowsHaveNoPerfSamples(t *testing.T) {
	records := []ChannelTestRecord{
		{Success: true, ResponseTime: 800},
		{Success: true, ResponseTime: 900},
	}

	overview := BuildModelHealthOverview("m", records, 0, 0, 0)

	require.Equal(t, 2, overview.LatencySamples)
	// 最近秩法在偶数样本上取偏小那一档：2 个样本的 p50 = 第 1 个
	require.Equal(t, 800, overview.LatencyP50)
	require.Zero(t, overview.TtftSamples)
	require.Zero(t, overview.TpsSamples)
	require.Zero(t, overview.Tps)
}

// 折线按桶返回，空桶也占位（前端据此画"这段时间没人用"）。
func TestBuildModelHealthOverviewSeriesCoversEmptyBuckets(t *testing.T) {
	records := []ChannelTestRecord{
		{Success: true, ResponseTime: 100, CreatedAt: 1000},
		{Success: true, ResponseTime: 300, CreatedAt: 3400},
	}

	overview := BuildModelHealthOverview("m", records, 1000, 4000, 1000)

	require.Len(t, overview.Series, 4)
	require.Equal(t, 1, overview.Series[0].RequestCount)
	require.Zero(t, overview.Series[1].RequestCount)
	require.Equal(t, 1, overview.Series[2].RequestCount)
	require.Zero(t, overview.Series[3].RequestCount)
	require.Equal(t, int64(1000), overview.Series[0].Start)
	require.Equal(t, 100, overview.Series[0].LatencyP50)
	require.Equal(t, 300, overview.Series[2].LatencyP50)
}
