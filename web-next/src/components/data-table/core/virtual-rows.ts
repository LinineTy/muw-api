// @muw-owned
/**
 * 虚拟滚动：算出「哪一段行要在 DOM 里」以及上下两块占位高度。
 *
 * 纯函数，不碰 DOM。行高按统一值处理，由 hook 按实测行高自校正。
 */

/** 行高首帧估算（px）——只影响第一帧，随后自校正 */
export const DEFAULT_VIRTUAL_ROW_HEIGHT = 48

/** 视口上下各多渲染几行，滚动时不至于露白 */
export const DEFAULT_VIRTUAL_OVERSCAN = 6

export type VirtualWindow = {
  /** 起始行下标（含） */
  startIndex: number
  /** 结束行下标（不含） */
  endIndex: number
  /** 上方占位高度 */
  topHeight: number
  /** 下方占位高度 */
  bottomHeight: number
}

export function computeVirtualWindow(input: {
  count: number
  scrollTop: number
  viewportHeight: number
  rowHeight: number
  overscan?: number
}): VirtualWindow {
  const count = Math.max(0, Math.floor(input.count))
  if (count === 0) {
    return { startIndex: 0, endIndex: 0, topHeight: 0, bottomHeight: 0 }
  }

  const rowHeight =
    input.rowHeight > 0 ? input.rowHeight : DEFAULT_VIRTUAL_ROW_HEIGHT
  const overscan = Math.max(
    0,
    Math.floor(input.overscan ?? DEFAULT_VIRTUAL_OVERSCAN)
  )
  const viewportHeight = Math.max(0, input.viewportHeight)
  const scrollTop = Math.max(0, input.scrollTop)

  const firstVisible = Math.floor(scrollTop / rowHeight)
  const startIndex = Math.min(Math.max(0, firstVisible - overscan), count - 1)
  const visibleCount = Math.ceil(viewportHeight / rowHeight) + overscan * 2 + 1
  const endIndex = Math.min(count, startIndex + Math.max(1, visibleCount))

  return {
    startIndex,
    endIndex,
    topHeight: startIndex * rowHeight,
    bottomHeight: (count - endIndex) * rowHeight,
  }
}

/** 行高取已渲染行的中位数：个别高行（换行、图片）不至于把整体带偏 */
export function medianRowHeight(
  heights: number[],
  fallback = DEFAULT_VIRTUAL_ROW_HEIGHT
): number {
  const valid = heights.filter(
    (height) => Number.isFinite(height) && height > 0
  )
  if (!valid.length) {
    return fallback
  }
  const sorted = [...valid].sort((a, b) => a - b)
  return sorted[Math.floor(sorted.length / 2)]
}
