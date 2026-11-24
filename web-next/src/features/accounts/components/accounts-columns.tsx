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
/* oxlint-disable react/only-export-components -- 列定义、单元格组件和 useAccountsColumns 同文件维护，拆开只会让调用点更难读 */
import type { ColumnDef } from '@tanstack/react-table'
import type { LucideIcon } from 'lucide-react'
import {
  AlertTriangle,
  CheckCircle2,
  KeyRound,
  Layers2,
  Pencil,
  Rocket,
  Sparkles,
  Trash2,
  UnlockKeyhole,
  XCircle,
  Zap,
} from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTableColumnHeader } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { formatCurrencyUSD } from '@/lib/format'

import { isCodingPlanMonitored } from '../constants'
import { accountHasProxy, readAccountKeyless } from '../setting'
import { ACCOUNT_STATUS, type AccountListItem } from '../types'
import { BalanceRefreshButton } from './balance-refresh-button'
import { CodingPlanQuotaCell } from './coding-plan-quota-cell'

function AccountAttributeBadge({
  icon: Icon,
  label,
  count,
}: {
  icon: LucideIcon
  label: string
  count?: number
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={<span className='inline-flex' aria-label={label} />}
      >
        <Badge variant='secondary' className='gap-0.5 px-1 text-[10px]'>
          <Icon className='size-3' />
          {count ? <span className='tabular-nums'>{count}</span> : null}
        </Badge>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}

function typeLabel(type: number): string {
  const option = CHANNEL_TYPE_OPTIONS.find((o) => o.value === type)
  return option?.label ?? String(type)
}

function AccountStatusCell({
  status,
  autoControl,
}: {
  status: number
  /** 该账户开了套餐余量自动控制：状态旁标一个闪电，悬停说明。 */
  autoControl?: boolean
}) {
  const { t } = useTranslation()
  const enabled = status === ACCOUNT_STATUS.ENABLED
  const autoDisabled = status === ACCOUNT_STATUS.AUTO_DISABLED
  return (
    <div className='flex items-center gap-1'>
      <StatusBadge
        label={
          enabled
            ? t('Enabled')
            : autoDisabled
              ? t('Auto Disabled')
              : t('Manually Disabled')
        }
        icon={enabled ? CheckCircle2 : autoDisabled ? AlertTriangle : XCircle}
        variant={enabled ? 'success' : autoDisabled ? 'warning' : 'neutral'}
        size='sm'
      />
      {autoControl && (
        <TooltipProvider delay={150}>
          <Tooltip>
            <TooltipTrigger render={<span className='inline-flex' />}>
              <Badge variant='secondary' className='px-1 text-[10px]'>
                <Zap className='size-3' />
              </Badge>
            </TooltipTrigger>
            <TooltipContent>{t('Auto control')}</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}
    </div>
  )
}

/**
 * 引用渠道单元格：外显渠道编号（超过两个折叠成 +N），悬停看编号 + 渠道名。
 * 账户 N:N 后一个账户可被多个渠道引用；渠道名太长会把列撑开，编号更紧凑。
 */
function ReferencedChannelsCell({ item }: { item: AccountListItem }) {
  const { t } = useTranslation()
  const channels = item.channels ?? []
  if (channels.length === 0) {
    return (
      <span className='text-muted-foreground text-sm'>
        {t('Not referenced')}
      </span>
    )
  }
  const shown = channels.slice(0, 2)
  const rest = channels.length - shown.length
  return (
    <TooltipProvider delay={100}>
      <Tooltip>
        <TooltipTrigger render={<span className='cursor-default text-sm' />}>
          {shown.map((ch) => `#${ch.id}`).join('、')}
          {rest > 0 ? ` +${rest}` : ''}
        </TooltipTrigger>
        <TooltipContent>
          <div className='flex flex-col gap-0.5'>
            {channels.map((ch) => (
              <span key={ch.id} className='text-xs'>
                #{ch.id} {ch.name}
              </span>
            ))}
          </div>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  )
}

export function useAccountsColumns(options: {
  onEdit: (id: number) => void
  onDelete: (id: number) => void
  /** 余量自动刷新开关（账户页工具栏控制），透传给余量单元格。 */
  autoRefreshQuota?: boolean
  /** 批量模式：首列插入勾选列 */
  enableSelection?: boolean
}): ColumnDef<AccountListItem>[] {
  const { t } = useTranslation()
  const {
    onEdit,
    onDelete,
    autoRefreshQuota = true,
    enableSelection = false,
  } = options
  return useMemo(
    () => [
      ...(enableSelection
        ? [
            {
              id: 'select',
              header: ({ table }) => (
                <Checkbox
                  checked={table.getIsAllPageRowsSelected()}
                  indeterminate={table.getIsSomePageRowsSelected()}
                  onCheckedChange={(value) =>
                    table.toggleAllPageRowsSelected(!!value)
                  }
                  aria-label={t('Select all')}
                  className='translate-y-[2px]'
                />
              ),
              cell: ({ row }) => (
                <Checkbox
                  checked={row.getIsSelected()}
                  onCheckedChange={(value) => row.toggleSelected(!!value)}
                  aria-label={t('Select row')}
                  className='translate-y-[2px]'
                />
              ),
              enableSorting: false,
              enableHiding: false,
              size: 40,
            } satisfies ColumnDef<AccountListItem>,
          ]
        : []),
      {
        id: 'id',
        accessorFn: (item) => item.account.id,
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('ID')} />
        ),
        meta: { label: t('ID'), mobileHidden: true },
        cell: ({ row }) => (
          <TableId value={row.original.account.id} className='w-[60px]' />
        ),
        size: 80,
      },
      {
        id: 'name',
        accessorFn: (item) => item.account.name,
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Name')} />
        ),
        // 「查看」（列显隐）弹层取的是 meta.label —— header 是函数时它读不到，
        // 会退化成列 id（英文 name/type）；这里补上，与表头同一份译文。
        meta: { label: t('Name') },
        cell: ({ row }) => (
          <TooltipProvider delay={150}>
            <div className='flex items-center gap-1.5'>
              <span className='font-medium'>{row.original.account.name}</span>
              {row.original.account.auto_generated && (
                <AccountAttributeBadge icon={Sparkles} label={t('Auto')} />
              )}
              {readAccountKeyless(row.original.account.setting) && (
                <AccountAttributeBadge
                  icon={UnlockKeyhole}
                  label={t('Keyless access')}
                />
              )}
              {row.original.account.channel_info?.is_multi_key && (
                <AccountAttributeBadge
                  icon={Layers2}
                  label={t('Multi-key mode')}
                  count={row.original.account.channel_info?.multi_key_size}
                />
              )}
              {accountHasProxy(row.original.account.setting) && (
                <AccountAttributeBadge
                  icon={Rocket}
                  label={t('This account’s requests go through a proxy')}
                />
              )}
            </div>
          </TooltipProvider>
        ),
      },
      {
        id: 'type',
        accessorFn: (item) => item.account.type,
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Provider')} />
        ),
        meta: { label: t('Provider') },
        cell: ({ row }) => (
          <span className='text-sm'>
            {typeLabel(row.original.account.type)}
          </span>
        ),
      },
      {
        id: 'key',
        header: () => t('Key'),
        cell: ({ row }) => (
          <span className='inline-flex items-center gap-1 font-mono text-sm'>
            <KeyRound className='text-muted-foreground size-3' />
            {row.original.account.key_masked || '-'}
          </span>
        ),
      },
      {
        id: 'status',
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Status')} />
        ),
        cell: ({ row }) => (
          <AccountStatusCell
            status={row.original.account.status}
            autoControl={Boolean(row.original.account.coding_plan_auto_control)}
          />
        ),
      },
      {
        id: 'balance',
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Balance')} />
        ),
        cell: ({ row }) => (
          <span className='text-sm tabular-nums'>
            {formatCurrencyUSD(row.original.account.balance)}
          </span>
        ),
      },
      {
        id: 'channels',
        header: () => t('Referenced by'),
        cell: ({ row }) => <ReferencedChannelsCell item={row.original} />,
      },
      {
        id: 'coding_plan',
        header: () => t('Coding plan quota'),
        cell: ({ row }) => (
          <CodingPlanQuotaCell
            account={row.original.account}
            autoRefresh={autoRefreshQuota}
          />
        ),
      },
      {
        // 隐藏列：仅用于工具栏的「是否被引用 / 是否开启监控」筛选（toolbar 只在列存在时
        // 才渲染对应筛选），表格与卡片都不展示它。
        // enableHiding:false = 不参与「查看」（列显隐）——它是纯筛选载体，cell 返回 null，
        // 一旦被勾出来就是一条只有表头、内容空白的重复列（2026-09-13截图）。
        id: 'referenced',
        accessorFn: (item) => (item.channel_count > 0 ? 1 : 0),
        header: () => t('Referenced by'),
        enableHiding: false,
        cell: () => null,
      },
      {
        // 隐藏列：供「套餐余量监控」筛选使用（同 referenced：不参与列显隐）。
        id: 'disable_rule',
        header: () => t('Manual disable rule'),
        enableHiding: false,
        cell: ({ row }) => {
          const a = row.original.account
          const on = Boolean((a.disable_status_codes ?? '').trim())
          if (!on) {
            return <span className='text-muted-foreground/40 text-xs'>-</span>
          }
          const disabled = a.status !== 1
          return (
            <StatusBadge
              label={disabled ? t('Disabled by config rule') : t('Normal')}
              icon={disabled ? XCircle : CheckCircle2}
              variant={disabled ? 'danger' : 'success'}
              size='sm'
            />
          )
        },
        size: 140,
        enableSorting: false,
      },
      {
        id: 'monitoring',
        accessorFn: (item) =>
          isCodingPlanMonitored(item.account.coding_plan_provider) ? 1 : 0,
        header: () => t('Quota monitoring'),
        enableHiding: false,
        cell: () => null,
      },
      {
        id: 'actions',
        // 列名要**看得见**（原来写成 sr-only，界面上就是"操作列没有列名"）；
        // 文案沿用现成的 `Actions`＝「操作」（7 语言都有，零 locale 改动）
        header: () => t('Actions'),
        // 右侧固定：表格横向滚动时行操作始终留在右边（与渠道 / 密钥 / 用户表同一约定，
        // 走 DataTable 的 `meta.pinned`，见 core/column-pinning.ts）
        meta: { pinned: 'right' as const },
        cell: ({ row }) => {
          const referenced = row.original.channel_count > 0
          return (
            <div className='flex justify-end gap-1'>
              <BalanceRefreshButton account={row.original.account} />
              <TooltipProvider delay={100}>
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <Button
                        variant='ghost'
                        size='icon-sm'
                        aria-label={t('Edit')}
                        onClick={() => onEdit(row.original.account.id)}
                      />
                    }
                  >
                    <Pencil className='size-3.5' />
                  </TooltipTrigger>
                  <TooltipContent>{t('Edit')}</TooltipContent>
                </Tooltip>
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <Button
                        variant='ghost'
                        size='icon-sm'
                        aria-label={t('Delete')}
                        disabled={referenced}
                        onClick={() => onDelete(row.original.account.id)}
                      />
                    }
                  >
                    <Trash2 className='size-3.5' />
                  </TooltipTrigger>
                  <TooltipContent>
                    {referenced
                      ? t('Account is referenced by channels')
                      : t('Delete')}
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
          )
        },
      },
    ],
    [enableSelection, t, onEdit, onDelete, autoRefreshQuota]
  )
}
