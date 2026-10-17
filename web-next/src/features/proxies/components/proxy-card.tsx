// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { parseProbeResults } from '../probe'
import type { ProxyListItem } from '../types'

/** 代理卡片：与账户卡片同一套骨架（名称行 → 属性行 → 两列字段 → 可选的分隔块），
 *  表格视图的列 cell 直接复用（flexRender）。启停 / 探测状态 / 延时 / 探测时间各自成项。 */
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

  const labelClass = 'text-muted-foreground text-[11px] font-medium select-none'
  const dot = (
    <span className='text-muted-foreground/40' aria-hidden='true'>
      ·
    </span>
  )
  const probeResults = parseProbeResults(proxy.probe_results)

  return (
    <div
      data-state={isSelected ? 'selected' : undefined}
      className='flex flex-col gap-2.5'
    >
      {/* 名称行：名称在左，行操作贴右上 */}
      <div className='flex items-start justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-2'>
          <span className={cn('shrink-0', labelClass)}>#{proxy.id}</span>
          <div className='min-w-0 truncate text-sm'>{renderCell('name')}</div>
        </div>
        <div className='flex shrink-0 items-center'>
          {renderCell('actions')}
        </div>
      </div>

      {/* 属性行：启停状态 · 认证 · 被引用 一行平铺 */}
      <div className='flex flex-wrap items-center gap-x-2 gap-y-1 text-xs'>
        <span className='inline-flex items-center gap-1.5'>
          <span className={labelClass}>{t('Status')}</span>
          {renderCell('status')}
        </span>
        {dot}
        <span className='inline-flex items-center gap-1.5'>
          <span className={labelClass}>{t('Auth')}</span>
          {renderCell('auth')}
        </span>
        {dot}
        <span className='inline-flex items-center gap-1.5'>
          <span className={labelClass}>{t('Used by')}</span>
          {renderCell('refs')}
        </span>
      </div>

      {/* 地址 / 探测状态：卡片宽，两列并排 */}
      <div className='grid grid-cols-1 gap-x-4 gap-y-2 @md/content:grid-cols-2'>
        <div className='min-w-0'>
          <div className={cn('mb-1', labelClass)}>{t('Address')}</div>
          <div className='min-w-0 truncate text-sm'>{renderCell('url')}</div>
        </div>
        <div className='min-w-0'>
          <div className={cn('mb-1', labelClass)}>{t('Probe status')}</div>
          <div className='min-w-0 truncate text-sm'>
            {renderCell('probe_status')}
          </div>
        </div>
      </div>

      {/* 延时 / 探测时间：各自成项，不拼成一行 */}
      <div className='grid grid-cols-1 gap-x-4 gap-y-2 border-t pt-2 @md/content:grid-cols-2'>
        <div className='min-w-0'>
          <div className={cn('mb-1', labelClass)}>{t('Latency')}</div>
          <div className='min-w-0 text-sm'>{renderCell('probe_ms')}</div>
        </div>
        <div className='min-w-0'>
          <div className={cn('mb-1', labelClass)}>{t('Probed at')}</div>
          <div className='min-w-0 truncate text-sm'>
            {renderCell('probe_at')}
          </div>
        </div>
      </div>

      {/* 逐靶子结果：配了靶子才会有 */}
      {probeResults.length > 0 && (
        <div className='min-w-0 border-t pt-2'>
          <div className={cn('mb-1', labelClass)}>{t('Probe sources')}</div>
          <div className='space-y-0.5'>
            {probeResults.map((result) => (
              <div
                key={result.target}
                className='text-muted-foreground min-w-0 truncate font-mono text-[11px]'
              >
                {result.ok ? '✓' : '✗'} {result.ms}ms · {result.target}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

export const ProxyCard = memo(ProxyCardComponent)
