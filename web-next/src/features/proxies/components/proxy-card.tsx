// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { ProxyListItem } from '../types'

/**
 * 代理卡片：标题块（编号 + 名称 + 行操作）在上，字段网格在下，两块之间分隔线。
 *
 * 字段一律「标签在上、值在下」，内容字号统一 text-sm（只有标题加粗，徽标保持徽标
 * 大小）；地址独占整行。逐探测源结果只在「探测状态」的悬浮提示里给，卡片上不再
 * 重复列一遍。表格视图的列 cell 直接复用（flexRender）。
 */
function ProxyCardComponent({
  row,
  isSelected,
}: {
  row: Row<ProxyListItem>
  isSelected?: boolean
}) {
  const { t } = useTranslation()
  const cells = row.getAllCells()
  const proxy = row.original

  const renderCell = (id: string) => {
    const cell = cells.find((item) => item.column.id === id)
    if (!cell || !cell.column.columnDef.cell) return null
    return flexRender(cell.column.columnDef.cell, cell.getContext())
  }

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
            #{proxy.id}
          </span>
          <div className='min-w-0 truncate text-sm font-medium'>
            {renderCell('name')}
          </div>
        </div>
        <div className='flex shrink-0 items-center'>
          {renderCell('actions')}
        </div>
      </div>

      <div className='grid grid-cols-1 gap-x-4 gap-y-3 @md/content:grid-cols-2'>
        {field(t('Status'), renderCell('status'))}
        {field(t('Auth'), renderCell('auth'))}
        {field(t('Probe status'), renderCell('probe_status'))}
        {field(t('Used by'), renderCell('refs'))}
        <div className='min-w-0 @md/content:col-span-2'>
          {field(
            t('Address'),
            <div className='min-w-0 truncate font-mono'>
              {renderCell('url')}
            </div>
          )}
        </div>
        {field(t('Latency'), renderCell('probe_ms'))}
        {field(t('Probed at'), renderCell('probe_at'))}
      </div>
    </div>
  )
}

export const ProxyCard = memo(ProxyCardComponent)
