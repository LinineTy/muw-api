// @muw-owned
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { formatQuota } from '@/lib/format'

import { buildLimitRows, formatTimestamp } from '../lib'
import type { AdminUserSubscriptionSummary } from '../types'
import { SubscriptionAdminActions } from './subscription-admin-actions'
import { HistoryPurgeAction } from './subscription-history-purge-action'

function getSubscriptionStatusBadge(
  subscription: { status: string; end_time: number },
  t: (key: string) => string
) {
  if (subscription.status === 'deleted') {
    return (
      <StatusBadge label={t('Deleted')} variant='danger' copyable={false} />
    )
  }
  const isExpired =
    subscription.status !== 'cancelled' &&
    (subscription.status === 'expired' ||
      subscription.end_time <= Date.now() / 1000)
  const isActive = subscription.status === 'active' && !isExpired
  const isCancelled = subscription.status === 'cancelled'

  if (isActive) {
    return (
      <StatusBadge label={t('Active')} variant='success' copyable={false} />
    )
  }
  if (isCancelled) {
    return (
      <StatusBadge label={t('Cancelled')} variant='neutral' copyable={false} />
    )
  }
  return <StatusBadge label={t('Expired')} variant='neutral' copyable={false} />
}

export function useAdminSubscriptionsColumns(options?: {
  actions?: 'standard' | 'purge' | false
}): ColumnDef<AdminUserSubscriptionSummary>[] {
  const { t } = useTranslation()
  const actions = options?.actions ?? 'standard'

  return useMemo((): ColumnDef<AdminUserSubscriptionSummary>[] => {
    const columns: ColumnDef<AdminUserSubscriptionSummary>[] = [
      {
        accessorFn: (row) => row.subscription.id,
        id: 'id',
        header: t('ID'),
        meta: { mobileHidden: true },
        cell: ({ row }) => <TableId value={row.original.subscription.id} />,
        size: 60,
      },
      {
        accessorFn: (row) => row.subscription.user_id,
        id: 'user',
        header: t('User'),
        meta: { mobileTitle: true },
        cell: ({ row }) => {
          const { username, email } = row.original
          return (
            <div className='max-w-full min-w-0'>
              <div className='truncate font-medium'>{username}</div>
              {email && (
                <div className='text-muted-foreground truncate text-xs'>
                  {email}
                </div>
              )}
            </div>
          )
        },
        size: 180,
      },
      {
        accessorFn: (row) => row.plan_title || row.subscription.plan_id,
        id: 'plan',
        header: t('Plan'),
        cell: ({ row }) => {
          const { plan_title, subscription } = row.original
          return (
            <div className='max-w-full min-w-0'>
              <span className='truncate font-medium'>
                {plan_title || `${t('Subscription')} #${subscription.id}`}
              </span>
            </div>
          )
        },
        size: 160,
      },
      {
        accessorFn: (row) => row.subscription.status,
        id: 'status',
        header: t('Status'),
        meta: { mobileBadge: true },
        cell: ({ row }) =>
          getSubscriptionStatusBadge(row.original.subscription, t),
        size: 90,
      },
      {
        accessorFn: (row) => row.subscription.start_time,
        id: 'start_time',
        header: t('Start'),
        meta: { mobileHidden: true },
        cell: ({ row }) => (
          <span className='text-muted-foreground'>
            {formatTimestamp(row.original.subscription.start_time)}
          </span>
        ),
        size: 150,
      },
      {
        accessorFn: (row) => row.subscription.end_time,
        id: 'end_time',
        header: t('End'),
        meta: { mobileHidden: true },
        cell: ({ row }) => (
          <span className='text-muted-foreground'>
            {formatTimestamp(row.original.subscription.end_time)}
          </span>
        ),
        size: 150,
      },
      {
        id: 'usage',
        header: t('Usage'),
        enableSorting: false,
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const { subscription, plan } = row.original
          // 滚动窗口模型：每窗口一个胶囊（横排换行）；全部窗口额度 0 = 无限。
          const limitRows = buildLimitRows({ subscription, plan }, t)
          if (limitRows.length === 0) {
            return (
              <span className='text-muted-foreground'>{t('Unlimited')}</span>
            )
          }
          return (
            <div className='flex max-w-[320px] flex-wrap gap-x-1.5 gap-y-1'>
              {limitRows.map((r) => {
                const pct = Math.min(100, Math.round((r.used / r.total) * 100))
                // 用量级着色：>=90 红 / >=70 琥珀 / 其余中性，无进度条也一眼可见。
                let tone = 'border-border surface-tint-50 text-foreground'
                if (pct >= 90) {
                  tone =
                    'border-destructive/30 bg-destructive/10 text-destructive'
                } else if (pct >= 70) {
                  tone = 'border-warning/30 bg-warning/10 text-warning'
                }
                return (
                  <span
                    key={r.rowKey}
                    title={`${r.label}: ${formatQuota(r.used)} / ${formatQuota(r.total)}`}
                    className={`inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-[11px] leading-none whitespace-nowrap ${tone}`}
                  >
                    <span className='font-medium'>{r.period ?? r.label}</span>
                    <span className='tabular-nums opacity-80'>
                      {formatQuota(r.used)}/{formatQuota(r.total)}
                    </span>
                  </span>
                )
              })}
            </div>
          )
        },
        size: 160,
      },
    ]
    if (actions !== false) {
      columns.push({
        id: 'actions',
        header: t('Actions'),
        enableSorting: false,
        // 横向滚动时操作列要钉在右边（与套餐表 / 用户表同一写法），否则窄屏一滑就找不到。
        meta: { mobileHidden: true, pinned: 'right' as const },
        cell: ({ row }) =>
          actions === 'purge' ? (
            <HistoryPurgeAction summary={row.original} />
          ) : (
            <SubscriptionAdminActions summary={row.original} />
          ),
        // 三个 ghost icon-sm（28px）+ 间距 ≈ 92px，90 会挤到相邻的用量列上。
        size: 120,
      })
    }
    return columns
  }, [t, actions])
}
