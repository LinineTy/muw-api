// @muw-owned

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

import type { OsWidgetSize } from '@/components/layout/components/os-shell/os-widget'

/**
 * 桌面布局：**整张桌面一块网格**，图标与小组件都落在格子上、可以混排。
 *
 * 键 = 条目身份（`app:<应用 id>` / `widget:<组件 id>`），值 = 落格（列 / 行）。
 * 与窗口位置、组件显隐同级 —— 本机桌面偏好，存浏览器本地。
 *
 * 度量（与旧壳一致，图标与组件卡严格对齐）：
 *   列 7rem、行 6.25rem、列缝 0.25rem、行缝 0.5rem
 */
export type DesktopCell = { col: number; row: number }

/** 网格度量（rem）——改这里等于改桌面格子大小，图标与组件一起变 */
export const CELL = {
  colRem: 7,
  rowRem: 6.25,
  gapXRem: 0.25,
  gapYRem: 0.5,
} as const

export type DesktopMetrics = {
  colW: number
  rowH: number
  gapX: number
  gapY: number
  cols: number
  rows: number
}

export type DesktopSpan = { col: number; row: number }

/** 组件尺寸档 → 占几格（与 os-widget.tsx 的 SIZE_SPAN 同一套口径） */
export const WIDGET_SPAN: Record<OsWidgetSize, DesktopSpan> = {
  '1x1': { col: 1, row: 1 },
  '2x1': { col: 2, row: 1 },
  '2x2': { col: 2, row: 2 },
  '3x2': { col: 3, row: 2 },
  '3x3': { col: 3, row: 3 },
}
/**
 * 缺省落位时的扫描区域：
 * - `left`：图标 —— 从左上角**列优先**往下排（一列排满再排下一列，桌面的直觉）
 * - `right`：小组件 —— 从右上角往左排，贴住桌面右侧，与旧壳的"右栏组件"观感一致
 */
export type PlacedItem = {
  key: string
  span: DesktopSpan
  region?: 'left' | 'right'
}

type DesktopLayoutStore = {
  cells: Record<string, DesktopCell>
  setCell: (key: string, cell: DesktopCell) => void
  /** 整份替换：拖动落位后把"挤开"的结果一并冻住，刷新后不会再弹回去 */
  setCells: (cells: Record<string, DesktopCell>) => void
  reset: () => void
}

export const useDesktopLayoutStore = create<DesktopLayoutStore>()(
  persist(
    (set, get) => ({
      cells: {},
      setCell: (key, cell) => set({ cells: { ...get().cells, [key]: cell } }),
      setCells: (cells) => set({ cells }),
      reset: () => set({ cells: {} }),
    }),
    {
      name: 'app-desktop-layout',
      partialize: (state) => ({ cells: state.cells }),
    }
  )
)

/** 量出网格：格子尺寸随根字号（rem）走，列/行数随桌面实际大小走 */
export function measureGrid(
  width: number,
  height: number,
  rootFont: number
): DesktopMetrics {
  const colW = CELL.colRem * rootFont
  const rowH = CELL.rowRem * rootFont
  const gapX = CELL.gapXRem * rootFont
  const gapY = CELL.gapYRem * rootFont
  return {
    colW,
    rowH,
    gapX,
    gapY,
    cols: Math.max(1, Math.floor((width + gapX) / (colW + gapX))),
    rows: Math.max(1, Math.floor((height + gapY) / (rowH + gapY))),
  }
}

/** 落格 → 像素盒（相对桌面左上角） */
export function cellBox(
  cell: DesktopCell,
  span: DesktopSpan,
  metrics: DesktopMetrics
) {
  const { colW, rowH, gapX, gapY } = metrics
  return {
    left: cell.col * (colW + gapX),
    top: cell.row * (rowH + gapY),
    width: span.col * colW + (span.col - 1) * gapX,
    height: span.row * rowH + (span.row - 1) * gapY,
  }
}

function overlaps(
  a: DesktopCell,
  aSpan: DesktopSpan,
  b: DesktopCell,
  bSpan: DesktopSpan
) {
  return !(
    a.col + aSpan.col <= b.col ||
    b.col + bSpan.col <= a.col ||
    a.row + aSpan.row <= b.row ||
    b.row + bSpan.row <= a.row
  )
}

function fits(cell: DesktopCell, span: DesktopSpan, metrics: DesktopMetrics) {
  return (
    cell.col >= 0 &&
    cell.row >= 0 &&
    cell.col + span.col <= metrics.cols &&
    cell.row + span.row <= metrics.rows
  )
}

/** 从某格向外螺旋找最近的可落格（同距离时先上行、再左列） */
function nearestFree(
  from: DesktopCell,
  span: DesktopSpan,
  others: Array<{ cell: DesktopCell; span: DesktopSpan }>,
  metrics: DesktopMetrics
): DesktopCell | null {
  const taken = (cell: DesktopCell) =>
    others.some((other) => overlaps(cell, span, other.cell, other.span))
  const limit = metrics.cols + metrics.rows + 8
  for (let radius = 0; radius <= limit; radius += 1) {
    const candidates: DesktopCell[] = []
    for (let dx = -radius; dx <= radius; dx += 1) {
      for (let dy = -radius; dy <= radius; dy += 1) {
        if (Math.max(Math.abs(dx), Math.abs(dy)) !== radius) continue
        candidates.push({ col: from.col + dx, row: from.row + dy })
      }
    }
    // 同距离时优先"往右 / 往下"让位（跟桌面系统把图标挤开的直觉一致，
    // 避免被挤的卡片老往左上角跑）
    const forward = (cell: DesktopCell) =>
      cell.row > from.row || (cell.row === from.row && cell.col > from.col)
        ? 0
        : 1
    candidates.sort((a, b) => {
      const da = Math.abs(a.row - from.row) + Math.abs(a.col - from.col)
      const db = Math.abs(b.row - from.row) + Math.abs(b.col - from.col)
      if (da !== db) return da - db
      if (forward(a) !== forward(b)) return forward(a) - forward(b)
      if (a.row !== b.row) return a.row - b.row
      return a.col - b.col
    })
    const free = candidates.find(
      (cell) => fits(cell, span, metrics) && !taken(cell)
    )
    if (free) return free
  }
  return null
}

export function clampCell(
  cell: DesktopCell,
  span: DesktopSpan,
  metrics: DesktopMetrics
) {
  return {
    col: Math.max(0, Math.min(cell.col, metrics.cols - span.col)),
    row: Math.max(0, Math.min(cell.row, metrics.rows - span.row)),
  }
}

/**
 * 摆放求解：落格 + **挤开**。
 *
 * 有落格的条目按顺序先放；放到哪儿冲突了，就把**已在场、被它压住**的那个条目
 * 挤到最近空位（挤开这一下也可能再压到别人，所以循环直到不再冲突或有条目
 * 实在找不到空位 —— 后者允许重叠，不做无限推挤）。没有落格的条目最后从左上角
 * 找第一个放得下的位置。
 */
export function resolveLayout(
  items: PlacedItem[],
  stored: Record<string, DesktopCell>,
  metrics: DesktopMetrics
): Record<string, DesktopCell> {
  const placed: Array<{ key: string; cell: DesktopCell; span: DesktopSpan }> =
    []
  const result: Record<string, DesktopCell> = {}

  const settle = (entry: (typeof placed)[number]) => {
    for (let pass = 0; pass < 40; pass += 1) {
      const blocking = placed.find(
        (other) =>
          other !== entry &&
          overlaps(entry.cell, entry.span, other.cell, other.span)
      )
      if (!blocking) return
      const rest = placed.filter((other) => other !== blocking)
      const spare = nearestFree(
        blocking.cell,
        blocking.span,
        [...rest, entry],
        metrics
      )
      if (!spare) return
      blocking.cell = spare
      result[blocking.key] = spare
    }
  }

  for (const item of items) {
    const cell = stored[item.key]
    if (!cell) continue
    const target = clampCell(cell, item.span, metrics)
    const entry = { key: item.key, cell: target, span: item.span }
    placed.push(entry)
    result[item.key] = target
    settle(entry)
  }

  for (const item of items) {
    if (stored[item.key]) continue
    let cell: DesktopCell | null = null
    const free = (candidate: DesktopCell) =>
      fits(candidate, item.span, metrics) &&
      !placed.some((other) =>
        overlaps(candidate, item.span, other.cell, other.span)
      )
    if (item.region === 'right') {
      for (
        let row = 0;
        row <= metrics.rows - item.span.row && !cell;
        row += 1
      ) {
        for (let col = metrics.cols - item.span.col; col >= 0; col -= 1) {
          if (free({ col, row })) {
            cell = { col, row }
            break
          }
        }
      }
    } else {
      for (
        let col = 0;
        col <= metrics.cols - item.span.col && !cell;
        col += 1
      ) {
        for (let row = 0; row <= metrics.rows - item.span.row; row += 1) {
          if (free({ col, row })) {
            cell = { col, row }
            break
          }
        }
      }
    }
    const target = cell ?? {
      col: 0,
      row: Math.max(0, metrics.rows - item.span.row),
    }
    const entry = { key: item.key, cell: target, span: item.span }
    placed.push(entry)
    result[item.key] = target
    settle(entry)
  }

  return result
}
