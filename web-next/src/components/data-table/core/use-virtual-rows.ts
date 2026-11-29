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

/** 已渲染行最高与最矮差超过这个值（px）即认定行高不齐，放弃虚拟滚动 */
export const MIXED_HEIGHT_TOLERANCE = 1.5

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
  /**
   * 已渲染行的真实高度不齐（如某些行多一行内容）。
   *
   * 虚拟滚动按「一个行高 × 行号」算占位块，行高不齐时占位块必然与真实高度对不上：
   * 每滚出一行就净位移「真实行高 − 占位换算行高」，同时总高（= 行数 × 行高）也是假值，
   * 滚动条长度跟着变。更糟的是「量行高 → 改行高 → 渲染窗口行数变 → 再量」会形成
   * 反馈循环，中位数在两个值之间来回跳，静止状态下也会持续抖动。
   *
   * 因此量到不齐就置位，由调用方退回非虚拟渲染。
   */
  mixedHeights: boolean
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
  const [mixedHeights, setMixedHeights] = React.useState(false)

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

  // 换页 / 换数据后重新判断一次行高齐不齐
  React.useEffect(() => {
    setMixedHeights(false)
  }, [count, enabled])

  // 量真实行高（占位行除外）
  //
  // 两种退出条件：
  // ① 行高不齐（极差 > MIXED_HEIGHT_TOLERANCE）⇒ 置 mixedHeights，不再回写行高，
  //    由调用方退回非虚拟渲染；顺带掐断「改行高 → 窗口行数变 → 再量」的反馈循环；
  // ② 行高齐 ⇒ 回写中位数，与当前值差 > 0.5px 才写，避免亚像素来回抖。
  React.useEffect(() => {
    if (!enabled || mixedHeights) {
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
      const heights = Array.from(
        rows,
        (row) => row.getBoundingClientRect().height
      )
      const tallest = Math.max(...heights)
      const shortest = Math.min(...heights)
      if (tallest - shortest > MIXED_HEIGHT_TOLERANCE) {
        setMixedHeights(true)
        return
      }
      const measured = medianRowHeight(heights, rowHeight)
      if (Math.abs(measured - rowHeight) > 0.5) {
        setRowHeight(measured)
      }
    })
    return () => cancelAnimationFrame(frame)
  }, [
    enabled,
    mixedHeights,
    rowHeight,
    virtualWindow.startIndex,
    virtualWindow.endIndex,
    count,
  ])

  return { scrollRef, window: virtualWindow, mixedHeights }
}
