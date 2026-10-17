// @muw-owned
import { flexRender, type Row } from '@tanstack/react-table'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { ApiKey } from '../types'
import { ApiKeyQuotaCell } from './api-key-quota-cell'
import { ApiKeyActivityCell } from './api-key-timestamp-cell'
import {
  ApiKeyCell,
  IpRestrictionsCell,
  ModelLimitsCell,
} from './api-keys-cells'

/**
 * 密钥卡（卡片视图）：标题块（选择框 + 名称 + 行操作）在上，字段网格在下，两块之间
 * 分隔线。字段一律「标签在上、值在下」，内容字号统一 text-sm（只有标题加粗，徽标
 * 保持徽标大小）。
 *
 * 行选择 / 名称 / 状态 / 分组 / 过期走表格各列自带的 cell（`flexRender`）；**额度 /
 * 时间 / 模型限制 / IP 限制**四格用「卡片形态」渲染 —— 表格里那几格靠两段式表头或
 * 列宽才有意义（额度左「额度(单位)」右「已用」、时间行内标签、限制按列宽截断），
 * 直接搬进卡片会丢掉「已用」的归属与单位。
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
        <div className='text-muted-foreground mb-1 text-sm'>{label}</div>
        <div className='min-w-0 text-sm'>{node}</div>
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
          <div className='min-w-0 truncate text-sm font-medium'>
            {renderCell('name')}
          </div>
        </div>
        <div className='flex shrink-0 items-center gap-1'>
          {renderCell('actions')}
        </div>
      </div>

      <div className='grid grid-cols-1 gap-x-4 gap-y-3 border-t pt-3 @md/content:grid-cols-2'>
        {field(t('Status'), renderCell('status'))}
        <div className='min-w-0 @md/content:col-span-2'>
          {field(
            t('Key'),
            <div className='min-w-0 [&_*]:text-sm'>
              <ApiKeyCell apiKey={apiKey} />
            </div>
          )}
        </div>
        {field(
          t('Quota'),
          <div className='min-w-0 [&_*]:text-sm'>
            <ApiKeyQuotaCell apiKey={apiKey} now={now} variant='card' />
          </div>
        )}
        {field(
          t('Group'),
          <div className='min-w-0 [&_*]:text-sm'>{renderCell('group')}</div>
        )}
        {field(
          t('Time'),
          <div className='min-w-0 [&_*]:text-sm'>
            <ApiKeyActivityCell apiKey={apiKey} now={now} layout='columns' />
          </div>
        )}
        {field(t('Expires'), renderCell('expired_time'))}
        {/* 这两格自带标题（「Models …」/「IP Restriction …」），不要再套一层标签 */}
        <div className='min-w-0 [&_*]:text-sm'>
          <ModelLimitsCell apiKey={apiKey} detailsTrigger='click' />
        </div>
        <div className='min-w-0 [&_*]:text-sm'>
          <IpRestrictionsCell apiKey={apiKey} detailsTrigger='click' />
        </div>
      </div>
    </div>
  )
}

export const ApiKeyCard = memo(ApiKeyCardComponent)
