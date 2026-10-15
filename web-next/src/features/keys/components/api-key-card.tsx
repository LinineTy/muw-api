// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type { ApiKey } from '../types'

/**
 * 密钥卡（卡片视图）。各列自带的 cell 渲染器全部复用（flexRender），表格里的信息与
 * 交互保持一致：行选择、名称/备注、状态、密钥（脱敏 + 复制）、额度、分组、模型限制、
 * IP 限制、创建/使用与过期时间、行操作。
 *
 * 字段一律「标签在上、值在下」并放进 `min-w-0` 的网格单元：窄窗/长内容下标签不会
 * 被挤成竖排、字段之间也不会互相压（照账户卡那套）。多出来的值由各自的 cell 自行截断。
 */
function ApiKeyCardComponent({
  row,
  isSelected,
}: {
  row: Row<ApiKey>
  isSelected: boolean
}) {
  const { t } = useTranslation()
  const labelClass = 'text-muted-foreground text-[11px] font-medium select-none'
  const cells = row.getAllCells()

  const renderCell = (id: string) => {
    const cell = cells.find((c) => c.column.id === id)
    if (!cell || !cell.column.columnDef.cell) {
      return null
    }
    return flexRender(cell.column.columnDef.cell, cell.getContext())
  }

  const field = (id: string, label: string) => {
    const value = renderCell(id)
    if (!value) return null
    return (
      <div className='min-w-0'>
        <div className={cn('mb-1', labelClass)}>{label}</div>
        <div className='min-w-0'>{value}</div>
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
        <div className='min-w-0 flex-1'>{renderCell('key')}</div>
      </div>

      <div className='grid grid-cols-1 gap-x-4 gap-y-2 @md/content:grid-cols-2'>
        {field('quota', t('Quota'))}
        {field('group', t('Group'))}
        {field('activity_time', t('Time'))}
        {field('expired_time', t('Expires'))}
        {field('model_limits', t('Models'))}
        {field('allow_ips', t('IP Restriction'))}
      </div>
    </div>
  )
}

export const ApiKeyCard = memo(ApiKeyCardComponent)
