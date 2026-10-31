// @muw-owned

import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'

import { useAppInstancesStore } from './instance-store'
import {
  anyInstanceHasUnsavedChanges,
  instanceHasUnsavedChanges,
} from './leave-guard'

type PendingClose =
  | { kind: 'one'; instanceId: string }
  | { kind: 'others'; keepId: string }
  | { kind: 'all' }
  | null

/**
 * 关窗前的确认：内容上报过「有未保存改动」时先问一句，否则照常关闭。
 *
 * 覆盖几条不过路由的出口 —— 标题栏的 ×、窗口/ Dock 菜单里的「关闭」「关闭其它」
 * 「全部关闭」、以及手机壳最近任务里的 ×。路由内的跳转仍由
 * `FormNavigationGuard`（`useBlocker`）负责，两者互补。
 */
export function useCloseGuard() {
  const { t } = useTranslation()
  const instances = useAppInstancesStore((s) => s.instances)
  const closeInstance = useAppInstancesStore((s) => s.close)
  const closeAll = useAppInstancesStore((s) => s.closeAll)
  const [pending, setPending] = useState<PendingClose>(null)

  const dirtyAmong = useCallback(
    (list: { id: string }[]) =>
      list.some((item) => instanceHasUnsavedChanges(item.id)),
    []
  )

  const requestClose = useCallback(
    (instanceId: string) => {
      if (instanceHasUnsavedChanges(instanceId)) {
        setPending({ kind: 'one', instanceId })
        return
      }
      closeInstance(instanceId)
    },
    [closeInstance]
  )

  const requestCloseOthers = useCallback(
    (keepId: string) => {
      const others = instances.filter((item) => item.id !== keepId)
      if (dirtyAmong(others)) {
        setPending({ kind: 'others', keepId })
        return
      }
      for (const item of others) closeInstance(item.id)
    },
    [instances, dirtyAmong, closeInstance]
  )

  const requestCloseAll = useCallback(() => {
    if (anyInstanceHasUnsavedChanges()) {
      setPending({ kind: 'all' })
      return
    }
    closeAll()
  }, [closeAll])

  const runPending = (value: PendingClose) => {
    if (value?.kind === 'one') closeInstance(value.instanceId)
    if (value?.kind === 'others') {
      for (const item of instances) {
        if (item.id !== value.keepId) closeInstance(item.id)
      }
    }
    if (value?.kind === 'all') closeAll()
  }

  const closeConfirm = (
    <ConfirmDialog
      open={pending !== null}
      onOpenChange={(open) => {
        if (!open) setPending(null)
      }}
      title={t('Unsaved changes')}
      desc={t('This window has unsaved changes. Closing it discards them.')}
      confirmText={t('Discard changes')}
      destructive
      handleConfirm={() => {
        runPending(pending)
        setPending(null)
      }}
    />
  )

  return { requestClose, requestCloseOthers, requestCloseAll, closeConfirm }
}
