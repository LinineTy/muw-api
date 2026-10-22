// @muw-owned
/**
 * 模型级性能概览（健康页弹窗顶部）：把该模型窗口内所有渠道的记录合成四个结论，
 * 每个都带样本数；样本不足时显示「样本不足」而不是拿一两次请求的数字骗人。
 *
 * 口径（与后端 BuildModelHealthOverview 一致）：
 * - 成功率：同健康页卡片，client 错误不进分母、审核拦截算成功
 * - 延迟 p50/p95：只取成功请求，不用均值（长尾会把均值拉到毫无参考价值）
 * - 首字 p50 / 吞吐 t/s：只取流式且有 token 数的样本；吞吐用聚合比
 */
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import {
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { Skeleton } from '@/components/ui/skeleton'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { getModelHealthOverview } from '../api'

/** 少于此数不显示指标：一两次请求算出来的 100%/0% 只会误导。 */
export const MIN_SAMPLES = 20

function formatMs(value: number): string {
  if (!value) return '—'
  if (value < 1000) return `${value}ms`
  return `${(value / 1000).toFixed(value >= 10000 ? 0 : 1)}s`
}

function MetricCard({
  label,
  value,
  sub,
  tone,
  title,
}: {
  label: string
  value: string
  sub: string
  tone?: 'good' | 'warn' | 'bad' | 'muted'
  title?: string
}) {
  return (
    <div
      className='border-border/60 bg-muted/25 flex min-w-0 flex-col gap-0.5 rounded-lg border px-3 py-2'
      title={title}
    >
      <span className='text-muted-foreground truncate text-[11px]'>{label}</span>
      <span
        className={cn(
          'truncate font-mono text-base font-medium tabular-nums',
          tone === 'good' && 'text-emerald-600 dark:text-emerald-400',
          tone === 'warn' && 'text-amber-600 dark:text-amber-400',
          tone === 'bad' && 'text-destructive',
          tone === 'muted' && 'text-muted-foreground/70'
        )}
      >
        {value}
      </span>
      <span className='text-muted-foreground/80 truncate text-[10px]'>{sub}</span>
    </div>
  )
}

function successTone(rate: number): 'good' | 'warn' | 'bad' {
  if (rate >= 99) return 'good'
  if (rate >= 95) return 'warn'
  return 'bad'
}

export function ModelOverview({
  modelName,
  days,
}: {
  modelName: string
  days: number
}) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['model-health-overview', modelName, days],
    queryFn: () => getModelHealthOverview({ model: modelName, days }),
    retry: false,
    staleTime: 30_000,
  })

  const overview = query.data?.data
  const chartData = useMemo(() => {
    if (!overview) return []
    return overview.series.map((point) => {
      const date = new Date(point.start * 1000)
      return {
        label: `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`,
        // 空桶不画点：这里没人用，不代表延迟是 0
        latency: point.request_count > 0 ? point.latency_p50 : null,
        success: point.request_count > 0 ? point.success_rate : null,
      }
    })
  }, [overview])

  if (query.isLoading) {
    return (
      <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
        {Array.from({ length: 4 }).map((_, index) => (
          <Skeleton key={index} className='h-16 w-full' />
        ))}
      </div>
    )
  }
  if (!overview) return null

  const n = overview.request_count
  const enough = n >= MIN_SAMPLES
  const lowSample = t('Not enough samples (n={{n}})', { n })
  const lowSampleTitle = t('At least {{n}} samples required', { n: MIN_SAMPLES })

  const latencyValue =
    enough && overview.latency_samples > 0
      ? `${formatMs(overview.latency_p50)} · p95 ${formatMs(overview.latency_p95)}`
      : lowSample
  const ttftValue =
    enough && overview.ttft_samples > 0 ? formatMs(overview.ttft_p50) : lowSample
  const tpsValue =
    enough && overview.tps_samples > 0 ? `${overview.tps.toFixed(1)} t/s` : lowSample

  return (
    <div className='flex flex-col gap-3'>
      <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
        <MetricCard
          label={t('Success rate')}
          value={
            enough ? `${overview.success_rate.toFixed(1)}%` : lowSample
          }
          sub={`n=${formatNumber(n)}`}
          tone={enough ? successTone(overview.success_rate) : 'muted'}
          title={lowSampleTitle}
        />
        <MetricCard
          label={`${t('Latency')} p50`}
          value={latencyValue}
          sub={
            overview.latency_samples > 0
              ? `n=${formatNumber(overview.latency_samples)}`
              : '—'
          }
          tone={enough && overview.latency_samples > 0 ? undefined : 'muted'}
          title={lowSampleTitle}
        />
        <MetricCard
          label={`${t('First token')} p50`}
          value={ttftValue}
          sub={`${t('Streaming only')} · n=${formatNumber(overview.ttft_samples)}`}
          tone={enough && overview.ttft_samples > 0 ? undefined : 'muted'}
          title={lowSampleTitle}
        />
        <MetricCard
          label={t('Throughput')}
          value={tpsValue}
          sub={`${t('Streaming only')} · n=${formatNumber(overview.tps_samples)}`}
          tone={enough && overview.tps_samples > 0 ? undefined : 'muted'}
          title={lowSampleTitle}
        />
      </div>

      {chartData.length > 1 ? (
        <div className='flex flex-col gap-1'>
          <span className='text-muted-foreground text-[11px]'>
            {t('Latency trend')}
          </span>
          <div className='h-32 w-full'>
            <ResponsiveContainer width='100%' height='100%'>
              <ComposedChart
                data={chartData}
                margin={{ top: 4, right: 4, bottom: 0, left: 0 }}
              >
                <CartesianGrid
                  strokeDasharray='3 3'
                  className='stroke-border'
                  vertical={false}
                />
                <XAxis
                  dataKey='label'
                  tick={{ fontSize: 10 }}
                  tickLine={false}
                  axisLine={false}
                  interval='preserveStartEnd'
                  minTickGap={24}
                />
                <YAxis
                  yAxisId='latency'
                  tick={{ fontSize: 10 }}
                  tickLine={false}
                  axisLine={false}
                  width={38}
                  tickFormatter={(value: number) =>
                    value >= 1000 ? `${Math.round(value / 1000)}s` : `${value}`
                  }
                />
                <Tooltip
                  contentStyle={{
                    fontSize: 11,
                    borderRadius: 8,
                    padding: '6px 8px',
                  }}
                  labelStyle={{ fontSize: 11 }}
                />
                <Line
                  yAxisId='latency'
                  type='monotone'
                  dataKey='latency'
                  name={t('Latency')}
                  stroke='currentColor'
                  className='text-primary'
                  strokeWidth={1.6}
                  dot={false}
                  connectNulls
                  isAnimationActive={false}
                />
              </ComposedChart>
            </ResponsiveContainer>
          </div>
        </div>
      ) : null}
    </div>
  )
}
