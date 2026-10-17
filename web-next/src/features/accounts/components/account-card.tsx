// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { isCodingPlanMonitored } from '../constants'
import type { AccountListItem } from '../types'

/**
 * 账户卡片：标题块（编号 + 名称 + 徽标 + 行操作）在上，字段网格在下，两块之间分隔线。
 *
 * 字段一律「标签在上、值在下」，内容字号统一 text-sm（只有标题加粗，徽标保持徽标
 * 大小）；多密钥徽标跟名称放一起。表格视图的列 cell 全部复用（flexRender），
 * 信息与交互保持一致。
 */
function AccountCardComponent({
  row,
  isSelected,
}: {
  row: Row<AccountListItem>
  isSelected: boolean
}) {
  const { t } = useTranslation()
  const cells = row.getAllCells()
  const account = row.original.account

  const renderCell = (id: string) => {
    const cell = cells.find((item) => item.column.id === id)
    if (!cell || !cell.column.columnDef.cell) {
      return null
    }
    return flexRender(cell.column.columnDef.cell, cell.getContext())
  }

  const typeCell = renderCell('type')
  const nameCell = renderCell('name')
  const keyCell = renderCell('key')
  const statusCell = renderCell('status')
  const balanceCell = renderCell('balance')
  const channelsCell = renderCell('channels')
  const codingPlanCell = renderCell('coding_plan')
  const disableRuleCell = renderCell('disable_rule')
  const actionsCell = renderCell('actions')
  const monitored = isCodingPlanMonitored(account.coding_plan_provider)
  const hasDisableRule =
    Boolean((account.disable_status_codes ?? '').trim()) &&
    Boolean((account.disable_keywords ?? '').trim())

  const field = (label: string, node: ReactNode) => (
    <div className='min-w-0'>
      <div className='text-muted-foreground mb-1 text-xs'>{label}</div>
      <div className='min-w-0 text-sm'>{node}</div>
    </div>
  )

  return (
    <div
      data-state={isSelected ? 'selected' : undefined}
      className='flex min-w-0 flex-col gap-3'
    >
      <div className='flex items-start justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-2'>
          {renderCell('select')}
          <span className='text-muted-foreground shrink-0 text-sm'>
            #{account.id}
          </span>
          <div className='min-w-0 truncate text-sm font-medium'>{nameCell}</div>
        </div>
        <div className='flex shrink-0 items-center'>{actionsCell}</div>
      </div>

      <div className='grid grid-cols-1 gap-x-4 gap-y-3 @md/content:grid-cols-2'>
        {field(t('Status'), statusCell)}
        {field(t('Type'), typeCell)}
        {field(t('Balance'), balanceCell)}
        {field(t('Key'), keyCell)}
        <div className='min-w-0 @md/content:col-span-2'>
          {field(t('Referenced by'), channelsCell)}
        </div>
      </div>

      {hasDisableRule && (
        <div className='min-w-0 border-t pt-3'>
          <div className='text-muted-foreground mb-1 text-xs'>
            {t('Manual disable rule')}
          </div>
          <div className='min-w-0 text-sm'>{disableRuleCell}</div>
        </div>
      )}

      {monitored && (
        <div className='min-w-0 border-t pt-3'>
          <div className='text-muted-foreground mb-1 text-xs'>
            {t('Coding plan quota')}
          </div>
          <div className='min-w-0 text-sm'>{codingPlanCell}</div>
        </div>
      )}
    </div>
  )
}

/** 与渠道卡片同样 memo：只有自身行数据变化时才重渲染。 */
export const AccountCard = memo(AccountCardComponent)
