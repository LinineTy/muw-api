package model

import "sort"

// ModelHealthOverview 是「模型级」的性能概览：把该模型在窗口内所有渠道的记录合成
// 一个结论，给健康页弹窗顶部用。
//
// 口径与健康页其余部分一致（technicalSuccessRate：client 错误不进分母、审核拦截算
// 成功），区别只在于这里把成功的样本再拆出延迟/首字/生成速度三项，并且每项都带
// 样本数——样本不够时前端据此显示「样本不足」，而不是拿 1 次请求的 100% 骗人。
type ModelHealthOverview struct {
	ModelName        string `json:"model_name"`
	RequestCount     int    `json:"request_count"`
	SuccessCount     int    `json:"success_count"`
	UserTrafficCount int    `json:"user_traffic_count"`
	TestCount        int    `json:"test_count"`
	// SuccessRate 0-100，一位小数，口径同健康页卡片。
	SuccessRate float64 `json:"success_rate"`
	// ClientErrorCount / UpstreamErrorCount / ModerationCount 窗口内各责任方的失败条数。
	ClientErrorCount   int `json:"client_error_count"`
	UpstreamErrorCount int `json:"upstream_error_count"`
	ModerationCount    int `json:"moderation_count"`
	// LatencyP50 / LatencyP95 成功请求的耗时分位数(ms)，不用平均值——长尾会把
	// 均值拉到"看起来这渠道烂透了"（实测 GLM-5.3 窗口内均值 30.9s）。
	LatencyP50     int `json:"latency_p50"`
	LatencyP95     int `json:"latency_p95"`
	LatencySamples int `json:"latency_samples"`
	// TtftP50 流式首字耗时中位数(ms)，仅流式成功样本。
	TtftP50     int `json:"ttft_p50"`
	TtftSamples int `json:"ttft_samples"`
	// Tps 生成速度 = Σ输出 token ÷ Σ(总耗时-首字耗时)，仅流式且有 token 数的样本。
	// 用聚合比而不是每请求中位数：回答越长 t/s 天然越低，聚合比才是"这套渠道整体
	// 能跑多快"，与模型广场的口径一致。
	Tps        float64 `json:"tps"`
	TpsSamples int     `json:"tps_samples"`
	// Series 窗口内每个桶的走势（桶宽由调用方按 days 选）。
	Series []ModelHealthOverviewBucket `json:"series"`
	// LatencyHidden 普通用户视角：延迟/首字/吞吐一律不下发（与健康页其余部分
	// 遮蔽延迟的口径一致），只留成功率与次数——这些数字对普通用户没意义，
	// 还会暴露上游的响应速度。
	LatencyHidden bool `json:"latency_hidden,omitempty"`
}

// ModelHealthOverviewBucket 是概览折线上的一格。
type ModelHealthOverviewBucket struct {
	Start          int64   `json:"start"`
	RequestCount   int     `json:"request_count"`
	SuccessRate    float64 `json:"success_rate"`
	LatencyP50     int     `json:"latency_p50"`
	LatencyP95     int     `json:"latency_p95"`
	LatencySamples int     `json:"latency_samples"`
	TtftP50        int     `json:"ttft_p50"`
	TtftSamples    int     `json:"ttft_samples"`
	Tps            float64 `json:"tps"`
	TpsSamples     int     `json:"tps_samples"`
}

// overviewAcc 概览聚合过程中的累加器。
type overviewAcc struct {
	requestCount       int
	successCount       int
	clientErrorCount   int
	upstreamErrorCount int
	moderationCount    int
	latencies          []int
	ttfts              []int
	outputTokens       int64
	generationMs       int64
	tpsSamples         int
}

func (a *overviewAcc) add(r ChannelTestRecord) {
	a.requestCount++
	if r.Success {
		a.successCount++
		if r.ResponseTime > 0 {
			a.latencies = append(a.latencies, r.ResponseTime)
		}
		if r.TtftMs != nil && *r.TtftMs > 0 {
			a.ttfts = append(a.ttfts, *r.TtftMs)
		}
		// 生成速度只吃"流式 + 有首字时间 + 有 token 数 + 生成耗时为正值"的样本；
		// 非流式请求的总耗时里混着排队与首字，拿来算 t/s 会系统性偏低。
		if r.TtftMs != nil && r.OutputTokens != nil && *r.OutputTokens > 0 {
			if generationMs := r.ResponseTime - *r.TtftMs; generationMs > 0 {
				a.outputTokens += int64(*r.OutputTokens)
				a.generationMs += int64(generationMs)
				a.tpsSamples++
			}
		}
		return
	}
	switch r.ErrorKind {
	case ErrorKindClient:
		a.clientErrorCount++
	case ErrorKindModeration:
		a.moderationCount++
	default:
		a.upstreamErrorCount++
	}
}

func (a *overviewAcc) successRate() float64 {
	return technicalSuccessRate(a.successCount, a.moderationCount, a.requestCount, a.clientErrorCount)
}

// percentile 用最近秩法(nearest-rank)取分位数；空样本返回 0。
func percentile(values []int, p float64) int {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int, len(values))
	copy(sorted, values)
	sort.Ints(sorted)
	rank := int(float64(len(sorted)) * p)
	if float64(rank) < float64(len(sorted))*p {
		rank++
	}
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func (a *overviewAcc) tps() float64 {
	if a.generationMs <= 0 {
		return 0
	}
	return float64(a.outputTokens) / (float64(a.generationMs) / 1000)
}

// BuildModelHealthOverview 把窗口内的原始记录聚合成模型级概览。
// windowStart/windowEnd/bucketSeconds 由调用方按页面窗口选（与心跳条同一套桶宽），
// bucketSeconds<=0 时不产出折线。
func BuildModelHealthOverview(modelName string, records []ChannelTestRecord, windowStart, windowEnd, bucketSeconds int64) ModelHealthOverview {
	overview := ModelHealthOverview{ModelName: modelName}
	all := &overviewAcc{}
	buckets := map[int]*overviewAcc{}
	var order []int
	for _, record := range records {
		all.add(record)
		if record.Source == ChannelTestSourceUser {
			overview.UserTrafficCount++
		} else {
			overview.TestCount++
		}
		if bucketSeconds <= 0 || record.CreatedAt < windowStart {
			continue
		}
		index := int((record.CreatedAt - windowStart) / bucketSeconds)
		acc, ok := buckets[index]
		if !ok {
			acc = &overviewAcc{}
			buckets[index] = acc
			order = append(order, index)
		}
		acc.add(record)
	}

	overview.RequestCount = all.requestCount
	overview.SuccessCount = all.successCount
	overview.ClientErrorCount = all.clientErrorCount
	overview.UpstreamErrorCount = all.upstreamErrorCount
	overview.ModerationCount = all.moderationCount
	overview.SuccessRate = all.successRate()
	overview.LatencySamples = len(all.latencies)
	overview.LatencyP50 = percentile(all.latencies, 0.50)
	overview.LatencyP95 = percentile(all.latencies, 0.95)
	overview.TtftSamples = len(all.ttfts)
	overview.TtftP50 = percentile(all.ttfts, 0.50)
	overview.TpsSamples = all.tpsSamples
	overview.Tps = roundToOne(all.tps())

	if bucketSeconds > 0 && windowEnd > windowStart {
		sort.Ints(order)
		total := int((windowEnd-windowStart)/bucketSeconds) + 1
		overview.Series = make([]ModelHealthOverviewBucket, 0, total)
		for index := 0; index < total; index++ {
			point := ModelHealthOverviewBucket{Start: windowStart + int64(index)*bucketSeconds}
			if acc, ok := buckets[index]; ok && acc.requestCount > 0 {
				point.RequestCount = acc.requestCount
				point.SuccessRate = acc.successRate()
				point.LatencySamples = len(acc.latencies)
				point.LatencyP50 = percentile(acc.latencies, 0.50)
				point.LatencyP95 = percentile(acc.latencies, 0.95)
				point.TtftSamples = len(acc.ttfts)
				point.TtftP50 = percentile(acc.ttfts, 0.50)
				point.TpsSamples = acc.tpsSamples
				point.Tps = roundToOne(acc.tps())
			}
			overview.Series = append(overview.Series, point)
		}
	}
	return overview
}

// roundToOne 把 t/s 收到一位小数，避免前端显示 41.981234567。
func roundToOne(value float64) float64 {
	return float64(int(value*10+0.5)) / 10
}

// MaskOverviewLatency 抹掉概览里的延迟类指标（普通用户视角）：成功率与次数保留，
// 延迟/首字/吞吐连同每个桶里的这些字段一起清零，并打上 latency_hidden 标记让前端
// 不再渲染那几张卡。零值不是"0 秒"，前端必须按标记隐藏而不是显示成 0。
func MaskOverviewLatency(overview ModelHealthOverview) ModelHealthOverview {
	overview.LatencyHidden = true
	overview.LatencyP50 = 0
	overview.LatencyP95 = 0
	overview.LatencySamples = 0
	overview.TtftP50 = 0
	overview.TtftSamples = 0
	overview.Tps = 0
	overview.TpsSamples = 0
	if len(overview.Series) > 0 {
		series := make([]ModelHealthOverviewBucket, len(overview.Series))
		copy(series, overview.Series)
		for i := range series {
			series[i].LatencyP50 = 0
			series[i].LatencyP95 = 0
			series[i].LatencySamples = 0
			series[i].TtftP50 = 0
			series[i].TtftSamples = 0
			series[i].Tps = 0
			series[i].TpsSamples = 0
		}
		overview.Series = series
	}
	return overview
}
