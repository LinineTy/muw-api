// @muw-owned
import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { formatRelativeTime } from '@/features/channels/lib/channel-utils'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { getChannelTestRecords } from '../api'
import { successRateVariant } from '../lib/success-rate-tier'
import type { ModelHealthRow } from '../types'
import { ErrorKindTags } from './error-kind-tags'
import { HealthBlocks } from './health-blocks'

const RECORDS_STEP = 20
const RECORDS_MAX = 100

// ChannelBlock 是渠道弹窗里的一行渠道：折叠态给出结论（成功率、次数、延迟、
// 最后探测、来源、趋势线、错误分类）；管理员展开后可看最后错误全文与原始探测记录。
// 普通用户（后端已抹掉渠道名/延迟/错误原文）只看到折叠态，且没有展开入口。
export function ChannelBlock({ row, isAdmin }: { row: ModelHealthRow; isAdmin: boolean }) {
  const { t, i18n } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const [loaded, setLoaded] = useState(RECORDS_STEP)
  const variant = successRateVariant(row.success_rate)
  const canExpand = isAdmin

  const recordsQuery = useQuery({
    queryKey: [
      'channel-test-records',
      row.channel_id,
      row.model_name,
      loaded,
    ],
    queryFn: () =>
      getChannelTestRecords({
        channel_id: row.channel_id,
        model: row.model_name,
        page: 1,
        page_size: loaded,
      }),
    enabled: expanded && canExpand,
    retry: false,
  })

  const data = recordsQuery.data?.data
  let recordsContent: ReactNode = null
  if (recordsQuery.isLoading) {
    recordsContent = (
      <div className='space-y-1'>
        <Skeleton className='h-6 w-full' />
        <Skeleton className='h-6 w-full' />
      </div>
    )
  } else if (!data || data.records.length === 0) {
    recordsContent = (
      <p className='text-muted-foreground py-4 text-center text-xs'>
        {t('No records')}
      </p>
    )
  } else {
    recordsContent = (
      <>
        {data.records.map((record) => (
          <div
            key={record.id}
            className='grid grid-cols-[70px_58px_56px_1fr] items-center gap-2 border-t border-border/40 py-1 font-mono text-[10.5px] first:border-t-0'
          >
            <span className='text-muted-foreground tabular-nums'>
              {new Date(record.created_at * 1000).toLocaleTimeString(
                toIntlLocale(i18n.resolvedLanguage || i18n.language),
                { hour: '2-digit', minute: '2-digit', second: '2-digit' }
              )}
            </span>
            <StatusBadge
              label={record.success ? t('Success') : t('Failed')}
              variant={
                record.success
                  ? 'success'
                  : record.error_kind === 'client'
                    ? 'warning'
                    : 'danger'
              }
              copyable={false}
              className='justify-center'
            />
            <span className='text-muted-foreground tabular-nums'>
              {record.response_time}ms
            </span>
            <span className='min-w-0 truncate text-foreground/80'>
              {record.error_reason || '—'}
            </span>
          </div>
        ))}
      </>
    )
  }

  const total = data?.total ?? row.test_count

  return (
    <div className='border-t py-2.5 first:border-t-0 first:pt-3'>
      <button
        type='button'
        disabled={!canExpand}
        onClick={() => setExpanded((prev) => !prev)}
        aria-expanded={expanded}
        className={cn(
          'flex w-full items-center gap-2 text-left',
          canExpand && 'cursor-pointer'
        )}
      >
        {canExpand ? (
          <span className='text-muted-foreground w-2.5 shrink-0 text-[10px] leading-none'>
            {expanded ? '▾' : '▸'}
          </span>
        ) : null}
        <span className='min-w-0 truncate font-mono text-xs font-medium'>
          {row.channel_name || t('Channel #{{id}}', { id: row.channel_id })}
        </span>
        {row.channel_name ? (
          <span className='bg-muted text-muted-foreground shrink-0 rounded-md px-1.5 py-px font-mono text-[10.5px]'>
            #{row.channel_id}
          </span>
        ) : null}
        <span
          className={cn(
            'ml-auto shrink-0 font-mono text-[15px] font-semibold tabular-nums',
            variant === 'success'
              ? 'text-success'
              : variant === 'warning'
                ? 'text-warning'
                : variant === 'info'
                  ? 'text-info'
                  : 'text-destructive'
          )}
        >
          {row.success_rate.toFixed(1)}%
        </span>
      </button>

      <div className='text-muted-foreground mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]'>
        <span>
          {t('Test count')}{' '}
          <b className='text-foreground font-mono font-semibold tabular-nums'>
            {formatNumber(row.test_count)}
          </b>
        </span>
        {isAdmin ? (
          <span>
            {t('Average latency')}{' '}
            <b className='text-foreground font-mono font-semibold tabular-nums'>
              {row.avg_response_time}ms
            </b>
          </span>
        ) : null}
        <span>
          {t('Last probe')}{' '}
          <b className='text-foreground font-mono font-semibold'>
            {row.last_test_time
              ? formatRelativeTime(
                  row.last_test_time,
                  toIntlLocale(i18n.resolvedLanguage || i18n.language)
                )
              : t('No data')}
          </b>
        </span>
        {isAdmin ? (
          <span>
            {t('Real user traffic')}{' '}
            <b className='text-foreground font-mono font-semibold tabular-nums'>
              {formatNumber(row.user_traffic_count ?? 0)}
            </b>
          </span>
        ) : null}
      </div>

      <HealthBlocks buckets={row.trend} hideLatency={!isAdmin} />

      <ErrorKindTags
        upstream={row.upstream_error_count}
        client={row.client_error_count}
        moderation={row.moderation_count}
        className='mt-1.5'
      />

      {expanded && canExpand ? (
        <>
          {row.last_error ? (
            <div className='border-destructive bg-muted/40 mt-2 rounded-md border-l-2 px-2 py-1.5 font-mono text-[10.5px] break-words'>
              {row.last_error}
            </div>
          ) : null}
          <div className='border-border/60 bg-muted/20 mt-2 overflow-hidden rounded-lg border'>
            <div className='text-muted-foreground border-border/40 bg-muted/30 flex items-center gap-1.5 border-b px-2.5 py-1.5 text-[10.5px]'>
              {t('Raw probe records')}
              <b className='text-foreground font-mono'>
                {formatNumber(data?.records.length ?? 0)}
              </b>
              / {t('Total')}
              <b className='text-foreground font-mono'>{formatNumber(total)}</b>
            </div>
            <div className='max-h-72 overflow-y-auto px-2.5 py-1'>
              {recordsContent}
            </div>
            {data && data.records.length < total && total > loaded ? (
              <button
                type='button'
                onClick={() =>
                  setLoaded((prev) => Math.min(prev + RECORDS_STEP, RECORDS_MAX))
                }
                disabled={loaded >= RECORDS_MAX}
                className='text-muted-foreground hover:text-foreground border-border/40 w-full border-t py-1.5 text-center text-[10.5px]'
              >
                {t('Load more')}
              </button>
            ) : null}
          </div>
        </>
      ) : null}
    </div>
  )
}
