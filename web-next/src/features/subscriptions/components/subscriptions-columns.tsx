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
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { BadgeCell } from '@/components/data-table'
import { GroupBadge } from '@/components/group-badge'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { getCurrencyDisplay } from '@/lib/currency'
import { formatQuota } from '@/lib/format'

import {
  formatDuration,
  formatWindowDuration,
  parsePlanResetWindows,
} from '../lib'
import type { PlanRecord } from '../types'
import { DataTableRowActions } from './data-table-row-actions'

function parseAllowedGroups(raw?: string): string[] {
  if (!raw) return []
  try {
    const parsed: unknown = JSON.parse(raw)
    return Array.isArray(parsed)
      ? parsed.filter((g): g is string => typeof g === 'string')
      : []
  } catch {
    return []
  }
}

// 固定分组商品没有时长/额度/互斥组，相关列统一渲染占位符。
const NOT_APPLICABLE = <span className='text-muted-foreground'>—</span>

export function useSubscriptionsColumns(): ColumnDef<PlanRecord>[] {
  const { t } = useTranslation()
  const { meta: currencyMeta } = getCurrencyDisplay()
  const currencySymbol =
    currencyMeta.kind === 'tokens' ? '$' : currencyMeta.symbol

  return useMemo(
    (): ColumnDef<PlanRecord>[] => [
      {
        accessorFn: (row) => row.plan.id,
        id: 'id',
        header: t('ID'),
        meta: { mobileHidden: true },
        cell: ({ row }) => <TableId value={row.original.plan.id} />,
        size: 60,
      },
      {
        // 用显示文案做 accessor：客户端搜索按列值匹配，若放 'plan'/'group_pin'
        // 原始值，搜 "plan" 会命中全部套餐行。
        accessorFn: (row) =>
          row.kind === 'group_pin' ? t('Fixed Groups') : t('Subscription'),
        id: 'type',
        header: t('Type'),
        meta: { mobileBadge: true },
        cell: ({ row }) =>
          row.original.kind === 'group_pin' ? (
            <StatusBadge
              label={t('Fixed Groups')}
              variant='info'
              copyable={false}
              className='-ml-1.5'
            />
          ) : (
            <StatusBadge
              label={t('Subscription')}
              variant='neutral'
              copyable={false}
              className='-ml-1.5'
            />
          ),
        size: 110,
      },
      {
        accessorFn: (row) => row.plan.title,
        id: 'title',
        header: t('Plan'),
        meta: { mobileTitle: true },
        cell: ({ row }) => {
          const plan = row.original.plan
          return (
            <div className='max-w-full min-w-0'>
              <div className='truncate font-medium'>{plan.title}</div>
              {plan.subtitle && (
                <div className='text-muted-foreground truncate text-xs'>
                  {plan.subtitle}
                </div>
              )}
            </div>
          )
        },
        size: 200,
      },
      {
        accessorFn: (row) => row.plan.price_amount,
        id: 'price',
        header: t('Price'),
        cell: ({ row }) => (
          <span className='font-semibold text-emerald-600'>
            {currencySymbol}
            {Number(row.original.plan.price_amount || 0).toFixed(2)}
          </span>
        ),
        size: 100,
      },
      {
        id: 'duration',
        header: t('Validity'),
        cell: ({ row }) =>
          row.original.kind === 'group_pin' ? (
            NOT_APPLICABLE
          ) : (
            <span className='text-muted-foreground'>
              {formatDuration(row.original.plan, t)}
            </span>
          ),
        size: 100,
      },
      {
        id: 'reset',
        header: t('Quota Reset'),
        meta: { mobileHidden: true },
        cell: ({ row }) =>
          row.original.kind === 'group_pin' ? (
            NOT_APPLICABLE
          ) : (
            <span className='text-muted-foreground'>
              {t('Rolling windows')}
            </span>
          ),
        size: 100,
      },
      {
        accessorFn: (row) => row.plan.sort_order,
        id: 'sort_order',
        header: t('Sort Order'),
        meta: { mobileHidden: true },
        cell: ({ row }) => (
          <span className='text-muted-foreground'>
            {row.original.plan.sort_order}
          </span>
        ),
        size: 100,
      },
      {
        accessorFn: (row) => row.plan.priority,
        id: 'plan_tier',
        header: t('Plan Tier'),
        meta: { mobileHidden: true },
        cell: ({ row }) =>
          row.original.kind === 'group_pin' ? (
            NOT_APPLICABLE
          ) : (
            <span className='text-muted-foreground'>
              {row.original.plan.priority ?? 0}
            </span>
          ),
        size: 100,
      },
      {
        accessorFn: (row) => row.plan.enabled,
        id: 'enabled',
        header: t('Status'),
        meta: { mobileBadge: true },
        cell: ({ row }) =>
          row.original.plan.enabled ? (
            <StatusBadge
              label={t('Enabled')}
              variant='success'
              copyable={false}
              className='-ml-1.5'
            />
          ) : (
            <StatusBadge
              label={t('Disabled')}
              variant='neutral'
              copyable={false}
              className='-ml-1.5'
            />
          ),
        size: 80,
      },
      {
        id: 'payment',
        header: t('Payment Channel'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          // 渠道按套餐实际可用的方式渲染：关掉「允许余额支付」就不该再挂 Balance，
          // 免费套餐（价格 0）也不需要 Epay。两个都不可用时显示占位符。
          const plan = row.original.plan
          const channels = []
          if (Number(plan.price_amount || 0) > 0) {
            channels.push(
              <StatusBadge
                key='epay'
                label='Epay'
                variant='neutral'
                copyable={false}
              />
            )
          }
          if (plan.allow_balance_pay !== false) {
            channels.push(
              <StatusBadge
                key='balance'
                label={t('Balance')}
                variant='neutral'
                copyable={false}
              />
            )
          }
          if (channels.length === 0) return NOT_APPLICABLE
          return <BadgeCell>{channels}</BadgeCell>
        },
        size: 140,
      },
      {
        id: 'renew',
        header: t('Renewal'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          // 固定分组商品不卖时长、也不参与续费，抽屉里对它们不显示该开关 —— 这里同样不适用。
          if (row.original.kind === 'group_pin') return NOT_APPLICABLE
          const allowed = row.original.plan.allow_renew !== false
          return (
            <BadgeCell>
              <StatusBadge
                label={allowed ? t('Allowed') : t('Not allowed')}
                variant={allowed ? 'neutral' : 'warning'}
                copyable={false}
              />
            </BadgeCell>
          )
        },
        size: 100,
      },
      {
        id: 'upgrade_group',
        header: t('Upgrade Group'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const group = row.original.plan.upgrade_group
          if (!group) {
            return (
              <span className='text-muted-foreground'>{t('No Upgrade')}</span>
            )
          }
          return (
            <BadgeCell>
              <GroupBadge group={group} />
            </BadgeCell>
          )
        },
        size: 120,
      },
      {
        id: 'exclusive_group',
        header: t('Exclusive Group'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          if (row.original.kind === 'group_pin') return NOT_APPLICABLE
          const group = row.original.plan.exclusive_group
          return group ? (
            <GroupBadge group={group} />
          ) : (
            <span className='text-muted-foreground'>—</span>
          )
        },
        size: 120,
      },
      {
        id: 'limits',
        header: t('Quota Limits'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          if (row.original.kind === 'group_pin') return NOT_APPLICABLE
          const p = row.original.plan
          const windows = parsePlanResetWindows(p.reset_windows)
          // 全部窗口额度为 0 = 无限额度。
          if (
            windows.length > 0 &&
            windows.every((w) => Number(w.limit) <= 0)
          ) {
            return (
              <span className='text-muted-foreground'>{t('Unlimited')}</span>
            )
          }
          return (
            <span className='text-muted-foreground'>
              {windows
                .map(
                  (w) =>
                    `${formatWindowDuration(w, t)} ${formatQuota(w.limit || 0)}`
                )
                .join(' / ')}
            </span>
          )
        },
        size: 190,
      },
      {
        id: 'plan_limit_usage',
        header: t('Issued / Active'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          if (row.original.kind === 'group_pin') return NOT_APPLICABLE
          const p = row.original.plan
          const soldTotal = p.max_purchase_total ?? 0
          const activeTotal = p.max_active_total ?? 0
          if (
            !soldTotal &&
            !activeTotal &&
            !(p.sold_count ?? 0) &&
            !(p.active_count ?? 0)
          ) {
            return <span className='text-muted-foreground'>-</span>
          }
          const sold =
            soldTotal > 0
              ? `${p.sold_count ?? 0}/${soldTotal}`
              : `${p.sold_count ?? 0}/∞`
          const active =
            activeTotal > 0
              ? `${p.active_count ?? 0}/${activeTotal}`
              : `${p.active_count ?? 0}/∞`
          return (
            <span className='text-muted-foreground font-mono text-xs'>
              {sold} · {active}
            </span>
          )
        },
        size: 130,
      },
      {
        id: 'max_duration',
        header: t('Max Duration'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          if (row.original.kind === 'group_pin') return NOT_APPLICABLE
          const seconds = Number(row.original.plan.max_cumulative_seconds || 0)
          return seconds > 0 ? (
            <span className='text-muted-foreground'>
              {Math.floor(seconds / 86400)} {t('days')}
            </span>
          ) : (
            <span className='text-muted-foreground'>—</span>
          )
        },
        size: 100,
      },
      {
        id: 'allowed_groups',
        header: t('Allowed Groups'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const groups = parseAllowedGroups(row.original.plan.allowed_groups)
          if (groups.length === 0) {
            return <span className='text-muted-foreground'>{t('All')}</span>
          }
          return (
            <BadgeCell>
              {groups.map((g) => (
                <GroupBadge key={g} group={g} />
              ))}
            </BadgeCell>
          )
        },
        size: 150,
      },
      {
        id: 'actions',
        header: () => t('Actions'),
        cell: ({ row }) => <DataTableRowActions plan={row.original} />,
        meta: { pinned: 'right' as const },
      },
    ],
    [t, currencySymbol]
  )
}
