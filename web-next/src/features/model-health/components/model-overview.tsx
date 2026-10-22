// @muw-owned
/**
 * 模型级性能概览（健康页弹窗顶部）：把该模型窗口内所有渠道的记录合成四个结论，
 * 每个都带样本数；样本不足时显示「样本不足」而不是拿一两次请求的数字骗人。
 *
 * 口径（与后端 BuildModelHealthOverview 一致）：
 * - 成功率：同健康页卡片，client 错误不进分母、审核拦截算成功
 * - 延迟 p50/p95：只取成功请求；卡片主数字只放 p50，p95 走折线上的虚线，
 *   不再和 p50 挤在同一行文字里（"17s · p95 31s" 读起来太累）
 * - 首字 p50 / 吞吐 t/s：只取流式且有 token 数的样本；吞吐用聚合比
 * - 普通用户（latency_hidden）只看到成功率与次数，延迟类卡片不渲染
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
import { cn } from '@/lib/utils'

import { getModelHealthOverview } from '../api'

/** 少于此数不显示指标：一两次请求算出来的 100%/0% 只会误导。 */
export const MIN_SAMPLES = 20

/**
 * 折线横轴标签按窗口粒度选：一天看时分，一周看到「日 时」，更长的窗口只看日期。
 * 只用 HH:mm 的话，7/30 天窗口里每一格都叫「03:00」，读不出是哪天。
 */
function formatBucketLabel(start: number, days: number): string {
  const date = new Date(start * 1000)
  const hh = String(date.getHours()).padStart(2, '0')
  const mm = String(date.getMinutes()).padStart(2, '0')
  if (days <= 1) return `${hh}:${mm}`
  const day = `${date.getMonth() + 1}/${date.getDate()}`
  if (days <= 7) return `${day} ${hh}:${mm}`
  return day
}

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
  isAdmin,
}: {
  modelName: string
  days: number
  isAdmin: boolean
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
      return {
        label: formatBucketLabel(point.start, days),
        // 空桶不画点：这里没人用，不代表延迟是 0、成功率是 0
        latency: point.request_count > 0 ? point.latency_p50 : null,
        latencyP95: point.request_count > 0 ? point.latency_p95 : null,
        success: point.request_count > 0 ? point.success_rate : null,
      }
    })
  }, [overview, days])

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
  const lowSampleTitle = t('At least {{n}} samples required', { n: MIN_SAMPLES })
  // 服务端按角色下发 latency_hidden；老接口没这个字段时退回按角色判断
  const hideLatency = overview.latency_hidden ?? !isAdmin
  const sampleSub = (samples: number, streaming = false) =>
    streaming
      ? `${t('Streaming only')} · ${t('{{n}} samples', { n: samples })}`
      : t('{{n}} samples', { n: samples })

  return (
    <div className='flex select-none flex-col gap-3'>
      {enough ? (
        <div
          className={cn(
            'grid grid-cols-2 gap-2',
            hideLatency ? 'sm:grid-cols-2' : 'sm:grid-cols-4'
          )}
        >
          <MetricCard
            label={t('Success rate')}
            value={`${overview.success_rate.toFixed(1)}%`}
            sub={sampleSub(n)}
            tone={successTone(overview.success_rate)}
          />
          {!hideLatency ? (
            <>
              <MetricCard
                label={`${t('Latency')}${t('Median')}`}
                value={
                  overview.latency_samples > 0
                    ? formatMs(overview.latency_p50)
                    : '—'
                }
                sub={sampleSub(overview.latency_samples)}
              />
              <MetricCard
                label={`${t('First token')}${t('Median')}`}
                value={
                  overview.ttft_samples > 0
                    ? formatMs(overview.ttft_p50)
                    : '—'
                }
                sub={sampleSub(overview.ttft_samples, true)}
              />
              <MetricCard
                label={t('Throughput')}
                value={
                  overview.tps_samples > 0
                    ? `${overview.tps.toFixed(1)} t/s`
                    : '—'
                }
                sub={sampleSub(overview.tps_samples, true)}
              />
            </>
          ) : null}
        </div>
      ) : (
        // 样本不足时不再把四张卡都塞成「样本不足」，只留成功率 + 一句说明，
        // 否则每格都截断成一堆省略号，挤得看不清。
        <div className='flex flex-col gap-1.5'>
          <MetricCard
            label={t('Success rate')}
            value={t('Not enough samples')}
            sub={sampleSub(n)}
            tone='muted'
            title={lowSampleTitle}
          />
          <span className='text-muted-foreground/80 text-[11px]'>
            {lowSampleTitle}
          </span>
        </div>
      )}

      {chartData.length > 1 ? (
        <div className='flex flex-col gap-1'>
          <div className='text-muted-foreground flex items-center gap-3 text-[11px]'>
            <span>{t('Latency trend')}</span>
            {!hideLatency ? (
              <span className='text-muted-foreground/70 flex items-center gap-2'>
                <span className='bg-primary inline-block h-[2px] w-4 rounded' />
                {t('Latency')}
                {t('Median')}
                <span className='border-muted-foreground/60 inline-block w-4 border-t border-dashed' />
                {t('95th percentile')}
              </span>
            ) : null}
            <span className='text-muted-foreground/70 flex items-center gap-2'>
              <span className='inline-block h-[2px] w-4 rounded bg-emerald-500/70' />
              {t('Success rate')}
            </span>
          </div>
          {/* recharts 的 svg 可被聚焦，浏览器会画 UA 焦点环（点一下就框住半张图）*/}
          <div className='h-32 w-full [&_svg]:outline-none [&_svg:focus]:outline-none'>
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
                <YAxis
                  yAxisId='success'
                  orientation='right'
                  domain={[0, 100]}
                  ticks={[0, 100]}
                  tick={{ fontSize: 10 }}
                  tickLine={false}
                  axisLine={false}
                  width={28}
                />
                <Tooltip
                  cursor={{ stroke: 'var(--border)', strokeWidth: 1 }}
                  contentStyle={{
                    fontSize: 11,
                    borderRadius: 8,
                    padding: '6px 8px',
                    backgroundColor: 'var(--popover)',
                    color: 'var(--popover-foreground)',
                    border: '1px solid var(--border)',
                  }}
                  labelStyle={{ fontSize: 11, color: 'var(--muted-foreground)' }}
                  itemStyle={{ color: 'var(--popover-foreground)' }}
                  formatter={(value, name) => {
                    if (typeof value !== 'number') return [value, name]
                    // 成功率带 %，延迟按 ms/s —— tooltip 里直接给 18741 没人读得懂
                    if (String(name) === t('Success rate')) {
                      return [`${value.toFixed(1)}%`, name]
                    }
                    return [formatMs(value), name]
                  }}
                />
                <Line
                  yAxisId='success'
                  type='monotone'
                  dataKey='success'
                  name={t('Success rate')}
                  stroke='rgb(16 185 129 / 0.7)'
                  strokeWidth={1.2}
                  dot={false}
                  activeDot={false}
                  connectNulls
                  isAnimationActive={false}
                />
                {!hideLatency ? (
                  <>
                    <Line
                      yAxisId='latency'
                      type='monotone'
                      dataKey='latencyP95'
                      name={`${t('Latency')} · ${t('95th percentile')}`}
                      className='stroke-muted-foreground/50'
                      strokeDasharray='3 3'
                      strokeWidth={1}
                      dot={false}
                      activeDot={false}
                      connectNulls
                      isAnimationActive={false}
                    />
                    <Line
                      yAxisId='latency'
                      type='monotone'
                      dataKey='latency'
                      name={`${t('Latency')}${t('Median')}`}
                      className='stroke-primary'
                      strokeWidth={1.6}
                      dot={false}
                      activeDot={false}
                      connectNulls
                      isAnimationActive={false}
                    />
                  </>
                ) : null}
              </ComposedChart>
            </ResponsiveContainer>
          </div>
        </div>
      ) : null}
    </div>
  )
}
