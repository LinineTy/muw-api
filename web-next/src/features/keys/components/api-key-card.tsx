// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiKey } from '../types'

const LABEL = 'text-muted-foreground text-[11px] font-medium select-none'

/**
 * 密钥卡（卡片视图）。复用各列自带的 cell 渲染器（flexRender），表格里的信息与交互
 * 全部保留：行选择、名称/备注、状态、密钥（脱敏 + 复制）、额度、分组、模型限制、
 * IP 限制、创建/使用与过期时间、行操作。做法与渠道卡 / 账户卡一致。
 */
function ApiKeyCardComponent({
  row,
  isSelected,
}: {
  row: Row<ApiKey>
  isSelected: boolean
}) {
  const { t } = useTranslation()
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
      <span className='flex items-center gap-1.5'>
        <span className={LABEL}>{label}</span>
        {value}
      </span>
    )
  }

  return (
    <div
      data-state={isSelected ? 'selected' : undefined}
      className='flex min-w-0 flex-col gap-3'
    >
      <div className='flex items-start justify-between gap-3'>
        <div className='flex min-w-0 items-center gap-2.5'>
          {renderCell('select')}
          {renderCell('name')}
        </div>
        <div className='flex shrink-0 items-center gap-1'>
          {renderCell('actions')}
        </div>
      </div>

      <div className='flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2'>
        {renderCell('status')}
        {renderCell('key')}
      </div>

      <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
        {field('quota', t('Quota'))}
        {field('group', t('Group'))}
      </div>

      <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
        {field('activity_time', t('Time'))}
        {field('expired_time', t('Expires'))}
        {field('model_limits', t('Models'))}
        {field('allow_ips', t('IP Restriction'))}
      </div>
    </div>
  )
}

export const ApiKeyCard = memo(ApiKeyCardComponent)
