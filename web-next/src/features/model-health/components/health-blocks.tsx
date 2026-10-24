// @muw-owned
import { useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { TrendBucket } from '../types'

// 视觉尺寸：4px 色块 + 1px 空隙。命中区（外层 span）取两者之和 —— 色块之间原先那
// 空隙不响应悬停，鼠标必须精确落在色块上才弹层；把空隙算进热区后整条连续
// 可悬停，视觉完全不变（色块仍居中，左右各留 1px）。
const BLOCK_SIZE = 4 // px
const BLOCK_GAP = 1 // px
const HIT_SIZE = BLOCK_SIZE + BLOCK_GAP // px

// bucketSuccessRate 桶的成功率（技术口径：请求侧错误不进分母、审核拦截计成功）。
// 分母为 0（整段只有请求侧错误）返回 null——没有有效样本，谈不上渠道有病。
function bucketSuccessRate(bucket: TrendBucket): number | null {
  const denom = bucket.test_count - bucket.client_error_count
  if (denom <= 0) return null
  return ((bucket.success_count + bucket.moderation_count) / denom) * 100
}

// bucketBackground 按桶成功率在 红→黄→绿 之间连续插值（不再分档跳色）：100% 全绿、
// 0% 全红，中间经黄过渡。没有探测的时段不画色块（露出条带的浅色底槽）——「这段没人用」
// 与「这段在失败」因此一眼可分，同时避免了整条被灰色小方块糊成一片。整段只有请求侧
// 错误时给中性黄：渠道没被有效调用，既不算成功，也不算渠道故障。
function bucketBackground(bucket: TrendBucket): string | undefined {
  if (bucket.test_count === 0) return undefined
  const rate = bucketSuccessRate(bucket)
  if (rate === null) return 'var(--warning)'
  const t = Math.min(1, Math.max(0, rate / 100))
  if (t >= 0.5) {
    const k = Math.round((t - 0.5) * 200)
    return `color-mix(in oklab, var(--warning) ${100 - k}%, var(--success) ${k}%)`
  }
  const k = Math.round(t * 200)
  return `color-mix(in oklab, var(--destructive) ${100 - k}%, var(--warning) ${k}%)`
}

function formatClock(ts: number, locale?: string): string {
  return new Date(ts * 1000).toLocaleTimeString(locale, {
    hour: '2-digit',
    minute: '2-digit',
  })
}

// HealthBlocks 把 (渠道, 模型) 的健康画在一条浅色底槽上：每格是一段时间（24 小时窗口
// 下 10 分钟、一周 1 小时、一月 6 小时）内该组合的全部探测汇总，颜色按该格成功率连续
// 插值；没有探测的时段留空（只看得见底槽）。格数按容器宽度自适应（从最新往回取）。
export function HealthBlocks({
  buckets,
  hideLatency = false,
}: {
  buckets: TrendBucket[]
  /** 普通用户视角：探测耗时不下发也不展示，tooltip 只给时间段、次数与成功率 */
  hideLatency?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const containerRef = useRef<HTMLDivElement>(null)
  const [containerWidth, setContainerWidth] = useState(0)
  const [hitSize, setHitSize] = useState(HIT_SIZE)

  // Observe the container ONCE. buckets 是每次父组件渲染都会新建的数组，用引用做
  // 依赖会反复重挂观测器，还可能漏掉两次之间的宽度变化。
  useLayoutEffect(() => {
    const el = containerRef.current
    if (!el) return
    const update = () => setContainerWidth(el.clientWidth)
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const hasBuckets = Boolean(buckets && buckets.length > 0)
  const count = hasBuckets
    ? Math.min(
        Math.max(1, Math.floor(containerWidth / hitSize)),
        buckets.length
      )
    : 0
  const visible = count > 0 ? buckets.slice(-count) : []
  // 桶宽由相邻桶起点推出（后端返回的桶是连续等宽的）
  const bucketSeconds =
    hasBuckets && buckets.length > 1 ? buckets[1].start - buckets[0].start : 0

  // Measure the real rendered hit area once blocks are visible (theme scale affects
  // the height-driven width of the wrapper), so the fit calc never overflows.
  //
  // ⚠️ 必须用**布局**宽度（offsetWidth）。getBoundingClientRect() 会把祖先的 transform
  // 一起算进来：弹窗入场是 zoom-in-95（scale 0.95），动画期间量到的是缩放后的 ≈4.78px
  // 而不是 5px ⇒ 格子数多算（636px 容器算出 133 格而不是 127 格）⇒ 内容横向溢出，
  // overflow-hidden 把**右侧最新那几格**裁掉（24 小时窗口下正好裁掉一小时，看着就像
  // 「弹窗里的条子比外面慢一小时」）。布局值与容器 clientWidth 同口径，且不受动画影响。
  const hasBlocks = visible.length > 0
  useLayoutEffect(() => {
    if (!hasBlocks) return
    const first = containerRef.current?.querySelector<HTMLElement>(
      '[data-health-block]'
    )
    if (!first) return
    const width = first.offsetWidth
    if (width > 0) setHitSize(width)
  }, [hasBlocks])

  return (
    <div
      ref={containerRef}
      className='bg-muted-foreground/12 flex h-2.5 min-w-0 flex-1 items-center overflow-hidden rounded-[2px]'
    >
      {visible.length === 0 ? (
        <span className='text-muted-foreground text-xs'>—</span>
      ) : (
        visible.map((bucket, index) => {
          const rate = bucketSuccessRate(bucket)
          const empty = bucket.test_count === 0
          return (
            // oxlint-disable-next-line react/no-array-index-key -- 桶起点已唯一，下标只作兜底
            <Tooltip key={`${bucket.start}-${index}`}>
              <TooltipTrigger
                render={
                  <span
                    data-health-block
                    className='flex h-3 w-[5px] shrink-0 cursor-default items-center justify-center'
                  >
                    {empty ? null : (
                      <span
                        data-health-cell
                        className='h-full w-[4px] rounded-[1px]'
                        style={{ background: bucketBackground(bucket) }}
                      />
                    )}
                  </span>
                }
              />
              <TooltipContent side='top' className='max-w-xs'>
                <p className='font-mono text-xs'>
                  {bucketSeconds > 0
                    ? `${formatClock(bucket.start, locale)} – ${formatClock(
                        bucket.start + bucketSeconds,
                        locale
                      )}`
                    : formatClock(bucket.start, locale)}
                </p>
                {empty ? (
                  <p className='text-muted-foreground text-xs'>
                    {t('No data')}
                  </p>
                ) : (
                  <>
                    <p className='font-mono text-xs'>
                      {t(
                        bucket.test_count === 1 ? '{{n}} test' : '{{n}} tests',
                        { n: formatNumber(bucket.test_count) }
                      )}
                      {rate === null ? '' : ` · ${rate.toFixed(1)}%`}
                      {!hideLatency && bucket.avg_response_time > 0
                        ? ` · ${bucket.avg_response_time}ms`
                        : ''}
                    </p>
                    {bucket.client_error_count > 0 ? (
                      <p className='text-muted-foreground font-mono text-[11px]'>
                        {formatNumber(bucket.client_error_count)} ×{' '}
                        {t('Bad request (client)')}
                      </p>
                    ) : null}
                    {bucket.upstream_error_count > 0 ? (
                      <p className='text-muted-foreground font-mono text-[11px]'>
                        {formatNumber(bucket.upstream_error_count)} ×{' '}
                        {t('Upstream error')}
                      </p>
                    ) : null}
                    {bucket.moderation_count > 0 ? (
                      <p className='text-muted-foreground font-mono text-[11px]'>
                        {formatNumber(bucket.moderation_count)} ×{' '}
                        {t('Content moderation')}
                      </p>
                    ) : null}
                  </>
                )}
              </TooltipContent>
            </Tooltip>
          )
        })
      )}
    </div>
  )
}
