// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type { ApiKey } from '../types'
import {
  ApiKeyCell,
  IpRestrictionsCell,
  ModelLimitsCell,
} from './api-keys-cells'
import { ApiKeyQuotaCell } from './api-key-quota-cell'
import { ApiKeyActivityCell } from './api-key-timestamp-cell'

/**
 * 密钥卡（卡片视图）。
 *
 * 行选择 / 名称 / 状态 / 分组 / 过期走表格各列自带的 cell（`flexRender`）；**额度 /
 * 时间 / 模型限制 / IP 限制**四格改用「卡片形态」的渲染 —— 表格里那几格靠两段式表头
 * 或列宽才有意义（额度左「额度(单位)」右「已用」、时间行内标签、限制按列宽截断），
 * 直接搬进卡片会丢掉「已用」的归属与单位。做法与密钥页既有的移动端卡片一致。
 *
 * 字段一律「标签在上、值在下」并放进 `min-w-0` 的网格单元：窄容器下标签不会被挤成
 * 竖排、字段之间也不会互相压（照账户卡那套）。
 */
function ApiKeyCardComponent({
  row,
  now,
  isSelected,
}: {
  row: Row<ApiKey>
  now: number
  isSelected: boolean
}) {
  const { t } = useTranslation()
  const labelClass = 'text-muted-foreground text-[11px] font-medium select-none'
  const cells = row.getAllCells()
  const apiKey = row.original

  const renderCell = (id: string) => {
    const cell = cells.find((c) => c.column.id === id)
    if (!cell || !cell.column.columnDef.cell) {
      return null
    }
    return flexRender(cell.column.columnDef.cell, cell.getContext())
  }

  const field = (label: string, node: ReactNode) => {
    if (node == null) return null
    return (
      <div className='min-w-0'>
        <div className={cn('mb-1', labelClass)}>{label}</div>
        <div className='min-w-0'>{node}</div>
      </div>
    )
  }

  return (
    <div
      data-state={isSelected ? 'selected' : undefined}
      className='flex min-w-0 flex-col gap-3'
    >
      <div className='flex items-start justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-2'>
          {renderCell('select')}
          <div className='min-w-0 truncate'>{renderCell('name')}</div>
        </div>
        <div className='flex shrink-0 items-center gap-1'>
          {renderCell('actions')}
        </div>
      </div>

      <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5'>
        {renderCell('status')}
        <div className='min-w-0 flex-1 [&_button:first-child]:max-w-full [&_button:first-child]:truncate [&_button:first-child]:px-0'>
          <ApiKeyCell apiKey={apiKey} />
        </div>
      </div>

      <div className='grid grid-cols-1 gap-x-4 gap-y-2 @md/content:grid-cols-2'>
        {field(
          t('Quota'),
          <ApiKeyQuotaCell apiKey={apiKey} now={now} variant='card' />
        )}
        {field(t('Group'), renderCell('group'))}
        {field(
          t('Time'),
          <ApiKeyActivityCell apiKey={apiKey} now={now} layout='columns' />
        )}
        {field(t('Expires'), renderCell('expired_time'))}
        {/* 这两格自带标题（「Models …」/「IP Restriction …」），不要再套一层标签 */}
        <div className='min-w-0'>
          <ModelLimitsCell apiKey={apiKey} detailsTrigger='click' />
        </div>
        <div className='min-w-0'>
          <IpRestrictionsCell apiKey={apiKey} detailsTrigger='click' />
        </div>
      </div>
    </div>
  )
}

export const ApiKeyCard = memo(ApiKeyCardComponent)
