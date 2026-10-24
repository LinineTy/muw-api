// @muw-owned
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { textColorMap } from '@/components/status-badge'
import { Card } from '@/components/ui/card'
import { formatRelativeTime } from '@/features/channels/lib/channel-utils'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { aggregateModel, mergeBuckets } from '../lib/aggregate'
import { successRateVariant } from '../lib/success-rate-tier'
import type { ModelHealthRow } from '../types'
import { ChannelsDialog } from './channels-dialog'
import { ErrorKindTags } from './error-kind-tags'
import { HealthBlocks } from './health-blocks'

/**
 * 模型卡：只放结论与趋势，明细全部收进渠道弹窗。
 *
 * 排版：模型名（左）· 最近探测 + 「N 个渠道 ›」（右）→ 合并心跳条 → 成功率 + T/R +
 * 平均延迟 → 错误分类标签。整张卡可点开渠道明细。
 */
export function ModelHealthCard({
  modelName,
  rows,
  days,
}: {
  modelName: string
  rows: ModelHealthRow[]
  days: number
}) {
  const { t, i18n } = useTranslation()
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = Boolean(userRole && userRole >= ROLE.ADMIN)
  const [open, setOpen] = useState(false)

  const stats = useMemo(() => aggregateModel(rows), [rows])
  const buckets = useMemo(() => mergeBuckets(rows), [rows])
  const rateClass = textColorMap[successRateVariant(stats.successRate)]

  return (
    <>
      <Card
        data-card-hover='false'
        role='button'
        tabIndex={0}
        onClick={() => setOpen(true)}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            setOpen(true)
          }
        }}
        className='hover:bg-accent/5 cursor-pointer gap-2 p-4 transition-colors'
      >
        <div className='flex items-center gap-2'>
          <span className='min-w-0 flex-1 truncate font-mono text-sm font-medium'>
            {modelName}
          </span>
          <span className='text-muted-foreground shrink-0 text-[10.5px] whitespace-nowrap'>
            {stats.lastTestTime
              ? formatRelativeTime(
                  stats.lastTestTime,
                  toIntlLocale(i18n.resolvedLanguage || i18n.language)
                )
              : t('No data')}
          </span>
          <span className='border-border bg-muted flex shrink-0 items-center gap-1 rounded-full border px-1.5 py-px text-[10px] leading-[14px] whitespace-nowrap'>
            {t('{{n}} channels', { n: formatNumber(stats.channelCount) })}
            <span className='text-muted-foreground'>›</span>
          </span>
        </div>

        <div>
          <HealthBlocks buckets={buckets} hideLatency={!isAdmin} />
        </div>

        {/* 底部留白挂在容器上：分类标签是条件渲染，不能让它顺带决定卡片的下边距 */}
        <div className='space-y-2'>
          <div className='flex flex-wrap items-baseline gap-x-3 gap-y-1'>
            <span
              className={cn(
                'font-mono text-xl leading-none font-semibold tabular-nums',
                rateClass
              )}
            >
              {stats.successRate.toFixed(1)}%
            </span>
            <span className='text-muted-foreground text-[11px]'>
              T{' '}
              <b className='text-foreground font-mono font-semibold tabular-nums'>
                {formatNumber(stats.testCount)}
              </b>
            </span>
            {stats.userTrafficCount > 0 ? (
              <span className='text-muted-foreground text-[11px]'>
                R{' '}
                <b className='text-foreground font-mono font-semibold tabular-nums'>
                  {formatNumber(stats.userTrafficCount)}
                </b>
              </span>
            ) : null}
            {isAdmin ? (
              <span className='text-muted-foreground text-[11px]'>
                {t('Average latency')}{' '}
                <b className='text-foreground font-mono font-semibold tabular-nums'>
                  {stats.avgResponseTime}ms
                </b>
              </span>
            ) : null}
          </div>

          <ErrorKindTags
            upstream={stats.upstreamErrorCount}
            client={stats.clientErrorCount}
            moderation={stats.moderationCount}
          />
        </div>
      </Card>

      <ChannelsDialog
        modelName={modelName}
        rows={rows}
        open={open}
        onOpenChange={setOpen}
        days={days}
      />
    </>
  )
}
