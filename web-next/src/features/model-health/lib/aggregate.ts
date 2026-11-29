// @muw-owned
import type { ModelHealthRow, TrendBucket } from '../types'

/**
 * 模型级汇总口径（**唯一来源**）
 *
 * 卡片头部与渠道弹窗标题都用这里，避免同一份数字在两处算法漂移：
 *  - 成功率走技术口径：请求侧错误不进分母、审核拦截计成功
 *  - 平均延迟按探测条数加权（各渠道测试数差异很大，不能简单平均）
 *  - 「最近探测」取各渠道里最新的那一次
 */
export interface ModelAggregate {
  channelCount: number
  testCount: number
  userTrafficCount: number
  successCount: number
  moderationCount: number
  clientErrorCount: number
  upstreamErrorCount: number
  /** 技术口径成功率（0~100），无有效样本时按 100 处理 */
  successRate: number
  avgResponseTime: number
  lastTestTime: number
}

export function aggregateModel(rows: ModelHealthRow[]): ModelAggregate {
  const sum = (pick: (row: ModelHealthRow) => number | undefined) =>
    rows.reduce((acc, row) => acc + (pick(row) ?? 0), 0)

  const testCount = sum((r) => r.test_count)
  const successCount = sum((r) => r.success_count)
  const clientErrorCount = sum((r) => r.client_error_count)
  const moderationCount = sum((r) => r.moderation_count)
  const denominator = testCount - clientErrorCount
  const successRate =
    denominator > 0
      ? ((successCount + moderationCount) / denominator) * 100
      : 100
  const weightedLatency = rows.reduce(
    (acc, row) => acc + row.avg_response_time * row.test_count,
    0
  )

  return {
    channelCount: new Set(rows.map((row) => row.channel_id)).size,
    testCount,
    userTrafficCount: sum((r) => r.user_traffic_count),
    successCount,
    moderationCount,
    clientErrorCount,
    upstreamErrorCount: sum((r) => r.upstream_error_count),
    successRate,
    avgResponseTime:
      testCount > 0 ? Math.round(weightedLatency / testCount) : 0,
    lastTestTime: rows.reduce(
      (acc, row) => Math.max(acc, row.last_test_time ?? 0),
      0
    ),
  }
}

/**
 * mergeBuckets 把该模型下各渠道的桶序列合成一条：所有渠道共用同一套时间桶
 * （同一查询窗口），按桶起点相加即可；平均耗时按探测条数加权。
 */
export function mergeBuckets(rows: ModelHealthRow[]): TrendBucket[] {
  const buckets = new Map<number, TrendBucket>()
  const latencySum = new Map<number, number>()
  for (const row of rows) {
    for (const bucket of row.trend) {
      const current = buckets.get(bucket.start)
      if (!current) {
        buckets.set(bucket.start, { ...bucket })
        latencySum.set(
          bucket.start,
          bucket.avg_response_time * bucket.test_count
        )
        continue
      }
      const sum =
        (latencySum.get(bucket.start) ?? 0) +
        bucket.avg_response_time * bucket.test_count
      latencySum.set(bucket.start, sum)
      current.test_count += bucket.test_count
      current.success_count += bucket.success_count
      current.client_error_count += bucket.client_error_count
      current.upstream_error_count += bucket.upstream_error_count
      current.moderation_count += bucket.moderation_count
      current.avg_response_time =
        current.test_count > 0 ? Math.round(sum / current.test_count) : 0
    }
  }
  return [...buckets.values()].sort((a, b) => a.start - b.start)
}
