// @muw-owned
import { describe, expect, it } from 'vitest'

import type { ModelHealthRow, TrendBucket } from '../../types'
import { aggregateModel, mergeBuckets } from '../aggregate'

function bucket(over: Partial<TrendBucket>): TrendBucket {
  return {
    start: 0,
    test_count: 0,
    success_count: 0,
    client_error_count: 0,
    upstream_error_count: 0,
    moderation_count: 0,
    avg_response_time: 0,
    ...over,
  }
}

function row(over: Partial<ModelHealthRow>): ModelHealthRow {
  return {
    channel_id: 1,
    channel_name: 'A',
    model_name: 'm',
    test_count: 0,
    success_count: 0,
    success_rate: 100,
    avg_response_time: 0,
    last_response_time: 0,
    last_test_time: 0,
    last_error: '',
    trend: [],
    ...over,
  }
}

describe('aggregateModel', () => {
  it('成功率走技术口径：请求侧错误不进分母、审核计成功', () => {
    const stats = aggregateModel([
      row({
        channel_id: 1,
        test_count: 4,
        success_count: 1,
        client_error_count: 1,
        upstream_error_count: 1,
        moderation_count: 1,
      }),
    ])
    // (成功1 + 审核1) / (4 - client1) = 66.7
    expect(stats.successRate).toBeCloseTo(66.7, 1)
    expect(stats.clientErrorCount).toBe(1)
    expect(stats.upstreamErrorCount).toBe(1)
    expect(stats.moderationCount).toBe(1)
  })

  it('平均延迟按探测条数加权，不是各渠道简单平均', () => {
    const stats = aggregateModel([
      row({ channel_id: 1, test_count: 90, avg_response_time: 1000 }),
      row({ channel_id: 2, test_count: 10, avg_response_time: 2000 }),
    ])
    // (90*1000 + 10*2000) / 100 = 1100（简单平均会是 1500）
    expect(stats.avgResponseTime).toBe(1100)
    expect(stats.channelCount).toBe(2)
  })

  it('渠道数去重、最近探测取最大值；无有效样本时成功率按 100', () => {
    const stats = aggregateModel([
      row({
        channel_id: 1,
        test_count: 1,
        client_error_count: 1,
        last_test_time: 100,
      }),
      row({
        channel_id: 1,
        test_count: 1,
        client_error_count: 1,
        last_test_time: 200,
      }),
      row({
        channel_id: 2,
        test_count: 1,
        client_error_count: 1,
        last_test_time: 150,
      }),
    ])
    expect(stats.channelCount).toBe(2)
    expect(stats.lastTestTime).toBe(200)
    expect(stats.successRate).toBe(100)
  })
})

describe('mergeBuckets', () => {
  it('按桶起点相加，延迟按条数加权，结果按时间升序', () => {
    const merged = mergeBuckets([
      row({
        channel_id: 1,
        trend: [
          bucket({
            start: 0,
            test_count: 2,
            success_count: 2,
            avg_response_time: 100,
          }),
          bucket({
            start: 600,
            test_count: 1,
            upstream_error_count: 1,
            avg_response_time: 300,
          }),
        ],
      }),
      row({
        channel_id: 2,
        trend: [
          bucket({
            start: 0,
            test_count: 1,
            upstream_error_count: 1,
            avg_response_time: 400,
          }),
        ],
      }),
    ])
    expect(merged).toHaveLength(2)
    expect(merged[0].start).toBe(0)
    expect(merged[0].test_count).toBe(3)
    expect(merged[0].success_count).toBe(2)
    expect(merged[0].upstream_error_count).toBe(1)
    // (2*100 + 1*400) / 3 = 200
    expect(merged[0].avg_response_time).toBe(200)
    expect(merged[1].start).toBe(600)
  })

  it('空输入返回空数组', () => {
    expect(mergeBuckets([])).toEqual([])
  })
})
