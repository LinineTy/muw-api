// @muw-owned
import { useQuery } from '@tanstack/react-query'

import { getModelHealth } from '@/features/model-health/api'
import type { TrendBucket } from '@/features/model-health/types'
import { useAuthStore } from '@/stores/auth-store'

/** 卡片健康度：24h 成功率 + 24 桶折线（null = 该时段没有探测）。 */
export type ModelHealthPoint = {
  rate: number
  series: (number | null)[]
}

const SERIES_BUCKETS = 24

/**
 * 把接口给的桶（一天 144 个 10 分钟桶）压成卡片要的 24 点：
 * 按桶聚合计数再算成功率，而不是对成功率求平均——空桶保持 null，
 * 折线在该处断开，与健康页心跳条「这段没人用 ≠ 这段在失败」的口径一致。
 */
function downsample(trend: TrendBucket[]): (number | null)[] {
  if (trend.length === 0) return []
  const series: (number | null)[] = []
  for (let i = 0; i < SERIES_BUCKETS; i++) {
    const start = Math.floor((i * trend.length) / SERIES_BUCKETS)
    const end = Math.max(
      start + 1,
      Math.floor(((i + 1) * trend.length) / SERIES_BUCKETS)
    )
    let test = 0
    let success = 0
    let moderation = 0
    let clientError = 0
    for (let j = start; j < end && j < trend.length; j++) {
      const bucket = trend[j]
      test += bucket.test_count
      success += bucket.success_count
      moderation += bucket.moderation_count
      clientError += bucket.client_error_count
    }
    const denom = test - clientError
    series.push(
      test > 0 && denom > 0 ? ((success + moderation) / denom) * 100 : null
    )
  }
  return series
}

/**
 * 模型广场卡片健康度的数据源。
 *
 * 复用模型健康页的聚合接口(/api/channel/health/models, 24h 窗口):
 * - 已登录 → 按 model_name 建 map(非管理员拿到的行已抹掉渠道名/延迟,
 *   同模型多渠道时取成功率最高的那条，折线也用那条的桶)
 * - 未登录 → 不发起请求,卡片不渲染健康度(pricing 页可公开)
 * - 请求失败(无权限/网络) → 静默降级,等同未登录
 */
export function useModelHealthStatus() {
  const isLoggedIn = Boolean(useAuthStore((s) => s.auth.user))

  return useQuery({
    queryKey: ['pricing-model-health', 1],
    queryFn: async () => {
      const res = await getModelHealth({ days: 1 })
      const map = new Map<string, ModelHealthPoint>()
      for (const row of res.data ?? []) {
        // 同一模型多行(管理员视角按渠道拆行)取最优成功率——健康度语义是
        // "这个模型能不能用",只要有任一可用渠道就不该标红。
        const prev = map.get(row.model_name)
        if (prev === undefined || row.success_rate > prev.rate) {
          map.set(row.model_name, {
            rate: row.success_rate,
            series: downsample(row.trend ?? []).map((value) =>
              value == null ? null : Math.round(value * 10) / 10
            ),
          })
        }
      }
      return map
    },
    enabled: isLoggedIn,
    staleTime: 5 * 60 * 1000,
    retry: false,
    refetchOnWindowFocus: false,
  })
}
