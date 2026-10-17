// @muw-owned
import type { Table } from '@tanstack/react-table'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'

import { DataTableBulkActions } from './toolbar/bulk-actions'

/**
 * 通用「批量删除」工具条（与密钥页同一形态：选中 → 浮动条 → 确认 → 逐条删）。
 *
 * 账户与代理后端只有单条删除接口，这里串行调用；某条失败即停，已删掉的不会回来，
 * 选中项保留，方便对着报错重试剩下的。
 */
export function DataTableBulkDeleteActions<TData>({
  table,
  entityName,
  getRowId,
  onDelete,
}: {
  table: Table<TData>
  entityName: string
  getRowId: (row: TData) => number
  onDelete: (id: number) => Promise<void>
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState(false)

  const ids = useMemo(
    () =>
      table
        .getFilteredSelectedRowModel()
        .rows.map((row) => getRowId(row.original)),
    [table, getRowId]
  )

  const handleConfirm = async () => {
    setPending(true)
    let done = 0
    try {
      for (const id of ids) {
        await onDelete(id)
        done += 1
      }
      toast.success(
        t('Deleted {{count}} {{entity}}', { count: done, entity: entityName })
      )
      table.resetRowSelection()
      setOpen(false)
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : t('Operation failed')
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <>
      <DataTableBulkActions table={table} entityName={entityName}>
        <Button
          variant='destructive'
          size='sm'
          onClick={() => setOpen(true)}
          disabled={ids.length === 0 || pending}
        >
          {t('Delete')}
        </Button>
      </DataTableBulkActions>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={t('Confirm Action')}
        desc={t('You are about to delete {{count}} {{entity}}.', {
          count: ids.length,
          entity: entityName,
        })}
        confirmText={t('Delete')}
        destructive
        isLoading={pending}
        handleConfirm={() => void handleConfirm()}
      />
    </>
  )
}
