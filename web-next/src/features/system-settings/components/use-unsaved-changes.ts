// @muw-owned

import { useEffect, type RefObject } from 'react'

import { useAppInstanceState } from '@/app/instance-context'
import { setInstanceDirty } from '@/app/leave-guard'

/**
 * 把「这个设置页有没有被改过」上报给窗口层。
 *
 * 判据是容器里发生过输入 / 勾选（含 Radix 那类 `role=switch` 的点击），提交时清零。
 * 不逐页接 `formState.isDirty`：49 个 section 各写各的 form，逐个接线必漏；这里
 * 只看容器内的事件，覆盖全部页面，代价是「改了又改回原值」也会问一次。
 */
export function useUnsavedChangesWatch(
  containerRef: RefObject<HTMLElement | null>
) {
  const instance = useAppInstanceState()
  const instanceId = instance?.id

  useEffect(() => {
    const el = containerRef.current
    if (!el || !instanceId) return

    const mark = () => setInstanceDirty(instanceId, true)
    const clear = () => setInstanceDirty(instanceId, false)
    const onClick = (event: Event) => {
      const target = event.target as HTMLElement | null
      if (!target?.closest) return
      if (
        target.closest(
          '[role="switch"],[role="radio"],[role="checkbox"],[role="combobox"]'
        )
      ) {
        mark()
      }
    }

    el.addEventListener('input', mark, true)
    el.addEventListener('change', mark, true)
    el.addEventListener('click', onClick, true)
    el.addEventListener('submit', clear, true)

    return () => {
      el.removeEventListener('input', mark, true)
      el.removeEventListener('change', mark, true)
      el.removeEventListener('click', onClick, true)
      el.removeEventListener('submit', clear, true)
      // 页面换了 / 关掉了：这条登记跟着失效，免得关别的窗口时被它误拦
      setInstanceDirty(instanceId, false)
    }
  }, [containerRef, instanceId])
}
