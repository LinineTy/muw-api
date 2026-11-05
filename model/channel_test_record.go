/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package model

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// ChannelTestSourceTest marks records produced by scheduled auto-tests and
// manual channel tests (synthetic probes).
const ChannelTestSourceTest = "test"

// ChannelTestSourceUser marks records produced by real user traffic.
const ChannelTestSourceUser = "user"

// 失败归类(error_kind)——模型健康页按责任方给失败块分色,替代"失败一律红":
//
//	client     请求自身的毛病(参数/格式/模型名/超上下文/余额不足/权限),换渠道
//	           也救不了,不算渠道的病 → 黄
//	moderation 上游正常处理并返回内容审核拦截——渠道活着且全链路工作 → 绿
//	upstream   上游/系统侧问题(限流/配额/超时/渠道key失效/上游原样 5xx) → 红
const (
	ErrorKindClient     = "client"
	ErrorKindModeration = "moderation"
	ErrorKindUpstream   = "upstream"
)

// moderationPatterns 内容审核特征。上游把审核拦截当业务结果返回(请求被正常
// 处理了),健康度语义上等价于成功。
var moderationPatterns = []string{
	"inappropriate content",
	"content_filter",
	"content policy",
	"sensitive", // input new_sensitive / sensitive_words 等
}

// clientPatterns 请求侧文本特征(上游透传的业务校验错误往往只剩文本)。
var clientPatterns = []string{
	"field ",  // field ReasoningEffort invalid / field Messages[0].Role invalid
	"must be", // must be set / must be one of / must be passed back
	"not supported",
	"not found", // model is not found
	"does not exist",
	"invalid request",
}

// upstreamPatterns 上游/系统侧文本特征。
// 注意不含 "bad response status code":那是本站给上游非 2xx 响应加的包装前缀
// (showBodyWhenFail 时拼在真实 message 前),不能作为上游责任的特征——这类错误
// 的责任方由状态码兜底判定(语义 4xx→client,429/401/403/5xx→upstream),删掉
// 后默认落兜底仍是红,行为不回退。
var upstreamPatterns = []string{
	"exhausted", // inference tpm exhausted / rpm exhausted
	"quota exceeded",
	"exceeded your current quota",
	"rate limit",
	"upstream", // upstream error / Upstream request failed
	"endpoint is unavailable",
	"internal server error",
	"do request failed",
	"session usage limit", // 上游套餐会话限额
}

func matchesAny(lowerMsg string, patterns []string) bool {
	for _, p := range patterns {
		if strings.Contains(lowerMsg, p) {
			return true
		}
	}
	return false
}

// ClassifyRelayError 把一次 relay 失败归类为 client / moderation / upstream。
// 判定顺序:结构化 errorCode 精确匹配 → 文本特征兜底 → 状态码 → 默认 upstream
// (拿不准的先标红,绝不把真实故障淡化成黄色)。nil 返回空串(调用方仅对失败记录)。
func ClassifyRelayError(apiErr *types.NewAPIError) string {
	if apiErr == nil {
		return ""
	}
	// 内容审核优先判定,避免被 client 的宽松文本(如 not supported)误吞。
	switch apiErr.GetErrorCode() {
	case types.ErrorCodeSensitiveWordsDetected, types.ErrorCodePromptBlocked:
		return ErrorKindModeration
	}
	lowerMsg := strings.ToLower(apiErr.Error())
	if matchesAny(lowerMsg, moderationPatterns) {
		return ErrorKindModeration
	}
	// 请求侧:改请求本身就能过(参数/格式/模型名/上下文窗口/余额/权限)。
	switch apiErr.GetErrorCode() {
	case types.ErrorCodeBadRequestBody,
		types.ErrorCodeReadRequestBodyFailed,
		types.ErrorCodeConvertRequestFailed,
		types.ErrorCodeContextWindowExceeded,
		types.ErrorCodeInvalidRequest,
		types.ErrorCodeAccessDenied,
		types.ErrorCodeInsufficientUserQuota,
		types.ErrorCodePreConsumeTokenQuotaFailed,
		types.ErrorCodeCreditScoreInsufficient,
		types.ErrorCodeModelNotFound:
		return ErrorKindClient
	}
	if matchesAny(lowerMsg, clientPatterns) {
		return ErrorKindClient
	}
	// 上游侧:明确的传输/响应错误码。BadResponseStatusCode 除外——它是
	// "上游原样返回非 2xx"的统一包装,真实语义在状态码里,单独分支判定。
	switch apiErr.GetErrorCode() {
	case types.ErrorCodeDoRequestFailed,
		types.ErrorCodeBadResponse,
		types.ErrorCodeBadResponseBody,
		types.ErrorCodeEmptyResponse,
		types.ErrorCodeReadResponseBodyFailed:
		return ErrorKindUpstream
	}
	// BadResponseStatusCode(上游非 2xx 包装,含非标准错误体如 Gemini 裸文本):
	// 状态码就是上游给出的判定。请求语义明确的 4xx(422 参数/格式,400/404/
	// 405/413/415 等)说明改请求才能过,归 client;401/403/429/5xx 是渠道
	// key/限流/故障,归 upstream。注意状态码可能已被渠道 status_code_mapping
	// 改写——那是站长配置的语义,尊重映射后的最终值。
	if apiErr.GetErrorCode() == types.ErrorCodeBadResponseStatusCode {
		switch apiErr.StatusCode {
		case 400, 404, 405, 413, 415, 422:
			return ErrorKindClient
		}
		return ErrorKindUpstream
	}
	if matchesAny(lowerMsg, upstreamPatterns) {
		return ErrorKindUpstream
	}
	// 状态码兜底:4xx 中请求语义明确的归 client;429/401/403/5xx 与未知
	// 一律 upstream——relay 阶段的 401/403 是渠道 key/上游鉴权问题,不是用户的。
	switch apiErr.StatusCode {
	case 400, 404, 405, 413, 415, 422:
		return ErrorKindClient
	}
	return ErrorKindUpstream
}

// IsSystemRejectionError 判断这次失败是不是"本站闸门拒绝"：限速、模型自动禁用、
// 选不到渠道、渠道没有可用账户。它们的共同点是请求根本没有到达上游 —— 既不是渠道
// 的病，也不是用户把请求写错了。
//
// 这类拒绝不进模型健康度（健康页只回答"这条渠道/模型还能不能干活"），但要写一条
// 使用日志留痕，见 service.RecordSystemRejectLog。
func IsSystemRejectionError(apiErr *types.NewAPIError) bool {
	if apiErr == nil {
		return false
	}
	switch apiErr.GetErrorCode() {
	case types.ErrorCodeRateLimitExceeded,
		types.ErrorCodeModelUnavailable,
		types.ErrorCodeGetChannelFailed,
		types.ErrorCodeChannelNoAvailableKey:
		return true
	}
	return false
}

// ChannelTestRecord persists one channel connectivity probe (scheduled
// auto-test, manual test or real user traffic) so channel/model health can be
// aggregated over time: success rate, latency trend and recent errors.
type ChannelTestRecord struct {
	Id           int    `json:"id"`
	ChannelId    int    `json:"channel_id" gorm:"index"`
	ChannelName  string `json:"channel_name"`
	ModelName    string `json:"model_name" gorm:"index"`
	Success      bool   `json:"success"`
	ResponseTime int    `json:"response_time"` // milliseconds
	ErrorReason  string `json:"error_reason" gorm:"type:text"`
	// ErrorKind 失败归类(ErrorKindClient/Moderation/Upstream),成功时为空。
	// NULL/空 = 旧数据(未分类),展示侧按 upstream 红色保守渲染。
	ErrorKind string `json:"error_kind" gorm:"type:varchar(16);index"`
	Source    string `json:"source"` // ChannelTestSourceTest | ChannelTestSourceUser
	// TtftMs 流式请求的首字耗时(ms)。探活、非流式请求与存量老数据都是 NULL
	// （用指针表示"没有这个样本"），健康页只对非 NULL 的样本算 TTFT。
	TtftMs *int `json:"ttft_ms,omitempty"`
	// OutputTokens 本次实际输出的 token 数（上游/计费口径）。NULL = 没拿到，
	// 这类样本不参与生成速度(t/s)计算。
	OutputTokens *int  `json:"output_tokens,omitempty"`
	CreatedAt    int64 `json:"created_at" gorm:"autoCreateTime;index"`
}

// TrendBucket 是心跳条上的一格：一段固定时长内该 (渠道, 模型) 的全部探测结果。
// 桶按时间等宽排列，**没有记录的桶也会返回**(全零)，前端据此把没人用的时段画成
// 灰块——"这段时间没人用"本身就是健康页要说的信息。成功率为技术口径(见
// technicalSuccessRate)，失败按 client/moderation/upstream 计数，前端 tooltip 用。
type TrendBucket struct {
	Start              int64 `json:"start"` // 桶起点(unix 秒，按桶宽对齐)
	TestCount          int   `json:"test_count"`
	SuccessCount       int   `json:"success_count"`
	ClientErrorCount   int   `json:"client_error_count"`
	UpstreamErrorCount int   `json:"upstream_error_count"`
	ModerationCount    int   `json:"moderation_count"`
	// AvgResponseTime 桶内平均耗时(ms)；非管理员视角下被抹成 0。
	AvgResponseTime int `json:"avg_response_time"`
}

// bucketAcc 聚合过程中的一个桶累加器。
type bucketAcc struct {
	testCount          int
	successCount       int
	clientErrorCount   int
	upstreamErrorCount int
	moderationCount    int
	latencySum         int64
}

// ModelHealthRow aggregates one (channel_id, model_name) pair over a window.
type ModelHealthRow struct {
	ChannelId        int           `json:"channel_id"`
	ChannelName      string        `json:"channel_name"`
	ModelName        string        `json:"model_name"`
	TestCount        int           `json:"test_count"`
	SuccessCount     int           `json:"success_count"`
	SuccessRate      float64       `json:"success_rate"` // 0-100, one decimal
	AvgResponseTime  int           `json:"avg_response_time"`
	LastResponseTime int           `json:"last_response_time"`
	LastTestTime     int64         `json:"last_test_time"`
	LastError        string        `json:"last_error"`
	LastErrorKind    string        `json:"last_error_kind"` // 最近一次展示错误的归类,配合圆点分色
	Trend            []TrendBucket `json:"trend"`
	// UserTrafficCount is how many of the TestCount records came from real user
	// traffic (ChannelTestSourceUser) rather than synthetic tests.
	UserTrafficCount int `json:"user_traffic_count"`
	// ClientErrorCount / ModerationCount 窗口内各类失败的条数。技术成功率把
	// client 错误从分母剔除、moderation 视作成功;原始成功率可由前端用
	// success_count/test_count 自行算出。
	ClientErrorCount   int `json:"client_error_count"`
	UpstreamErrorCount int `json:"upstream_error_count"`
	ModerationCount    int `json:"moderation_count"`
	// TopErrors 窗口内出现次数最多的失败原因（同文案合并计数，最多三条）。
	// 只有管理员看得到：单看一条 last_error 容易把"上游在报错"读成"渠道有毛病"。
	TopErrors []FailureBreakdownItem `json:"top_errors,omitempty"`
}

// FailureBreakdownItem 是某一条失败原因在窗口内的出现次数。
type FailureBreakdownItem struct {
	Reason string `json:"reason"`
	Kind   string `json:"kind,omitempty"`
	Count  int    `json:"count"`
}

// technicalSuccessRate 技术成功率 = (成功 + 审核拦截) / (总数 - client 错误)。
// 健康度语义是"换个正常请求,渠道能不能服务":client 错误是请求自身的毛病,
// 不该砸渠道的分数;moderation 是上游正常返回的业务结果,渠道工作正常。
// 分母归零(窗口内全是 client 错误)时返回 100——没有证据表明渠道有病。
func technicalSuccessRate(successCount, moderationCount, testCount, clientErrorCount int) float64 {
	denom := testCount - clientErrorCount
	if denom <= 0 {
		return 100
	}
	return math.Round(float64(successCount+moderationCount)/float64(denom)*1000) / 10
}

// AggregateChannelTestRecords groups probe records by (channel_id, model_name)
// and computes per-pair success rate, latency stats, the most recent failure
// reason and a bucketed time trend (one bucket per bucketSeconds, empty buckets
// included so idle stretches show up as gaps). Records may arrive in any order; the function
// sorts chronologically internally. The result order is first-seen.
func AggregateChannelTestRecords(records []ChannelTestRecord, windowStart, windowEnd, bucketSeconds int64) []ModelHealthRow {
	sorted := make([]ChannelTestRecord, len(records))
	copy(sorted, records)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].CreatedAt != sorted[j].CreatedAt {
			return sorted[i].CreatedAt < sorted[j].CreatedAt
		}
		return sorted[i].Id < sorted[j].Id
	})

	type acc struct {
		row        ModelHealthRow
		latencySum int64
		buckets    map[int]*bucketAcc
		// lastAnyErr / lastNonClientErr 分别记录"最近一次任意失败"与"最近一次
		// 非 client 失败"(含 kind 为空的旧数据,视作上游侧)。LastError 优先展示
		// 非 client 错误——用户传错参数不该把真正的渠道故障从详情里顶掉。
		lastAnyErr        string
		lastAnyKind       string
		lastNonClientErr  string
		lastNonClientKind string
		// errCounts 窗口内失败原因计数：key = kind + "\x00" + reason。
		errCounts map[string]*FailureBreakdownItem
	}
	groups := make(map[string]*acc)
	var order []string
	for _, r := range sorted {
		key := fmt.Sprintf("%d|%s", r.ChannelId, r.ModelName)
		a, ok := groups[key]
		if !ok {
			a = &acc{row: ModelHealthRow{ChannelId: r.ChannelId, ChannelName: r.ChannelName, ModelName: r.ModelName}}
			groups[key] = a
			order = append(order, key)
		}
		a.row.TestCount++
		if r.Success {
			a.row.SuccessCount++
		} else {
			switch r.ErrorKind {
			case ErrorKindClient:
				a.row.ClientErrorCount++
			case ErrorKindModeration:
				a.row.ModerationCount++
			default: // upstream 及空(旧数据未分类,保守计上游)
				a.row.UpstreamErrorCount++
			}
		}
		if r.Source == ChannelTestSourceUser {
			a.row.UserTrafficCount++
		}
		a.latencySum += int64(r.ResponseTime)
		if r.CreatedAt >= a.row.LastTestTime {
			a.row.LastTestTime = r.CreatedAt
			a.row.LastResponseTime = r.ResponseTime
		}
		if !r.Success && r.ErrorReason != "" {
			a.lastAnyErr = r.ErrorReason // chronological order → most recent wins
			a.lastAnyKind = r.ErrorKind
			if r.ErrorKind != ErrorKindClient {
				a.lastNonClientErr = r.ErrorReason
				a.lastNonClientKind = r.ErrorKind
			}
			if a.errCounts == nil {
				a.errCounts = make(map[string]*FailureBreakdownItem)
			}
			countKey := r.ErrorKind + "\x00" + r.ErrorReason
			item, ok := a.errCounts[countKey]
			if !ok {
				item = &FailureBreakdownItem{Reason: r.ErrorReason, Kind: r.ErrorKind}
				a.errCounts[countKey] = item
			}
			item.Count++
		}
		if bucketSeconds > 0 && r.CreatedAt >= windowStart {
			idx := int((r.CreatedAt - windowStart) / bucketSeconds)
			b, ok := a.buckets[idx]
			if !ok {
				b = &bucketAcc{}
				if a.buckets == nil {
					a.buckets = make(map[int]*bucketAcc)
				}
				a.buckets[idx] = b
			}
			b.testCount++
			if r.Success {
				b.successCount++
			} else {
				switch r.ErrorKind {
				case ErrorKindClient:
					b.clientErrorCount++
				case ErrorKindModeration:
					b.moderationCount++
				default:
					b.upstreamErrorCount++
				}
			}
			b.latencySum += int64(r.ResponseTime)
		}
	}

	rows := make([]ModelHealthRow, 0, len(order))
	for _, key := range order {
		a := groups[key]
		if a.row.TestCount > 0 {
			a.row.AvgResponseTime = int(math.Round(float64(a.latencySum) / float64(a.row.TestCount)))
		}
		a.row.SuccessRate = technicalSuccessRate(a.row.SuccessCount, a.row.ModerationCount, a.row.TestCount, a.row.ClientErrorCount)
		if a.lastNonClientErr != "" {
			a.row.LastError = a.lastNonClientErr
			a.row.LastErrorKind = a.lastNonClientKind
		} else {
			a.row.LastError = a.lastAnyErr
			a.row.LastErrorKind = a.lastAnyKind
		}
		a.row.TopErrors = topFailureBreakdown(a.errCounts, 3)
		a.row.Trend = buildTrendBuckets(a.buckets, windowStart, windowEnd, bucketSeconds)
		rows = append(rows, a.row)
	}
	return rows
}

// buildTrendBuckets 把桶累加器展开成完整桶列表(含空桶)，桶数由窗口长度决定；
// 尾部没有人用的桶同样返回，前端才会把"最近一段时间没人用"画出来。
func buildTrendBuckets(acc map[int]*bucketAcc, windowStart, windowEnd, bucketSeconds int64) []TrendBucket {
	if bucketSeconds <= 0 || windowEnd <= windowStart {
		return nil
	}
	// +1：包含 windowEnd 那一刻所在的桶，否则「刚刚」的记录会掉出列表
	count := int((windowEnd-windowStart)/bucketSeconds) + 1
	if count <= 0 {
		return nil
	}
	buckets := make([]TrendBucket, count)
	for i := range buckets {
		buckets[i].Start = windowStart + int64(i)*bucketSeconds
		b, ok := acc[i]
		if !ok {
			continue
		}
		buckets[i].TestCount = b.testCount
		buckets[i].SuccessCount = b.successCount
		buckets[i].ClientErrorCount = b.clientErrorCount
		buckets[i].UpstreamErrorCount = b.upstreamErrorCount
		buckets[i].ModerationCount = b.moderationCount
		if b.testCount > 0 {
			buckets[i].AvgResponseTime = int(math.Round(float64(b.latencySum) / float64(b.testCount)))
		}
	}
	return buckets
}

// topFailureBreakdown 取出现次数最多的失败原因（同文案合并），最多 limit 条。
func topFailureBreakdown(counts map[string]*FailureBreakdownItem, limit int) []FailureBreakdownItem {
	if len(counts) == 0 {
		return nil
	}
	items := make([]FailureBreakdownItem, 0, len(counts))
	for _, item := range counts {
		items = append(items, *item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Reason < items[j].Reason
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

// MaskChannelIdentityForViewer strips channel-identifying fields and
// per-channel latency/error details from per-(channel, model) rows for
// non-admin viewers.
//
// Non-admins DO see one row per (channel, model) — the model health page
// renders one card per channel carrying that channel's success rate — but the
// channel name, latency, last error and per-probe latency must not leave the
// server: ChannelId is the only channel identifier a normal user gets
// (the frontend labels it "Channel #<id>").
//
// Counts, rates and per-probe outcomes stay, so the model-level aggregates the
// page derives in the browser (test/real-traffic totals, merged heartbeat
// strip) are unchanged. Order is preserved; the input slice is not mutated.
// ApplyChannelNames overwrites each row's channel name with the live name from
// the channels table. The name stored on a test record is a snapshot taken when
// the probe was written, so a renamed channel would keep showing its old name
// (the aggregation also takes it from the oldest record in the window). Rows
// whose channel no longer exists keep the snapshot.
func ApplyChannelNames(rows []ModelHealthRow, idToName map[int]string) []ModelHealthRow {
	for i := range rows {
		if name, ok := idToName[rows[i].ChannelId]; ok {
			rows[i].ChannelName = name
		}
	}
	return rows
}

func MaskChannelIdentityForViewer(rows []ModelHealthRow) []ModelHealthRow {
	masked := make([]ModelHealthRow, 0, len(rows))
	for _, row := range rows {
		row.ChannelName = ""
		row.AvgResponseTime = 0
		row.LastResponseTime = 0
		row.LastError = ""
		row.LastErrorKind = ""
		row.TopErrors = nil
		if len(row.Trend) > 0 {
			trend := make([]TrendBucket, len(row.Trend))
			copy(trend, row.Trend)
			for i := range trend {
				trend[i].AvgResponseTime = 0
			}
			row.Trend = trend
		}
		masked = append(masked, row)
	}
	return masked
}
