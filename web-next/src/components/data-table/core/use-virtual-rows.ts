// @muw-owned
import * as React from 'react'

import {
  DEFAULT_VIRTUAL_OVERSCAN,
  DEFAULT_VIRTUAL_ROW_HEIGHT,
  computeVirtualWindow,
  medianRowHeight,
  type VirtualWindow,
} from './virtual-rows'

/** 占位行标记：量真实行高时按它把占位行排除掉 */
export const VIRTUAL_SPACER_ATTR = 'data-virtual-spacer'

export type UseVirtualRowsOptions = {
  enabled: boolean
  /** 当前页的数据行数 */
  count: number
  /** 行高首帧估算（px） */
  estimate?: number
  overscan?: number
}

export type UseVirtualRowsResult = {
  /** 挂到滚动容器（`overflow-auto` 那一层）上的 ref */
  scrollRef: (node: HTMLDivElement | null) => void
  /** 当前该渲染的行区间与上下占位高度 */
  window: VirtualWindow
}

/**
 * 表格虚拟滚动的 DOM 侧：跟踪滚动位置 / 视口高度，并量已渲染行的行高。
 *
 * 只负责报数，切片与占位行由 `data-table-view` 渲染。
 */
export function useVirtualRows({
  enabled,
  count,
  estimate = DEFAULT_VIRTUAL_ROW_HEIGHT,
  overscan = DEFAULT_VIRTUAL_OVERSCAN,
}: UseVirtualRowsOptions): UseVirtualRowsResult {
  const scrollElRef = React.useRef<HTMLDivElement | null>(null)
  const [scrollTop, setScrollTop] = React.useState(0)
  const [viewportHeight, setViewportHeight] = React.useState(0)
  const [rowHeight, setRowHeight] = React.useState(estimate)

  const scrollRef = React.useCallback((node: HTMLDivElement | null) => {
    scrollElRef.current = node
  }, [])

  const syncViewport = React.useCallback(() => {
    const el = scrollElRef.current
    if (el) {
      setViewportHeight(el.clientHeight)
    }
  }, [])

  // 视口高度：容器尺寸跟着窗口拖拽 / 最大化变，必须订阅
  React.useEffect(() => {
    if (!enabled) {
      return
    }
    syncViewport()
    if (typeof ResizeObserver === 'undefined') {
      return
    }
    const observer = new ResizeObserver(syncViewport)
    const el = scrollElRef.current
    if (el) {
      observer.observe(el)
    }
    return () => observer.disconnect()
  }, [enabled, syncViewport])

  React.useEffect(() => {
    const el = scrollElRef.current
    if (!enabled || !el) {
      return
    }
    const sync = () => setScrollTop(el.scrollTop)
    sync()
    el.addEventListener('scroll', sync, { passive: true })
    return () => el.removeEventListener('scroll', sync)
  }, [enabled])

  const virtualWindow = computeVirtualWindow({
    count,
    scrollTop,
    viewportHeight,
    rowHeight,
    overscan,
  })

  // 量真实行高（占位行除外）；与当前值差 >0.5px 才回写，避免来回抖动
  React.useEffect(() => {
    if (!enabled) {
      return
    }
    const el = scrollElRef.current
    if (!el) {
      return
    }
    const frame = requestAnimationFrame(() => {
      const rows = el.querySelectorAll(
        `tbody > tr:not([${VIRTUAL_SPACER_ATTR}])`
      )
      if (!rows.length) {
        return
      }
      const measured = medianRowHeight(
        Array.from(rows, (row) => row.getBoundingClientRect().height),
        rowHeight
      )
      if (Math.abs(measured - rowHeight) > 0.5) {
        setRowHeight(measured)
      }
    })
    return () => cancelAnimationFrame(frame)
  }, [
    enabled,
    rowHeight,
    virtualWindow.startIndex,
    virtualWindow.endIndex,
    count,
  ])

  return { scrollRef, window: virtualWindow }
}
