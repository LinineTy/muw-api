// @muw-owned

import { useMemo, useRef, useState } from 'react'

import type { OsWidgetSize } from '@/components/layout/components/os-shell/os-widget'
import {
  OS_WIDGETS,
  type OsWidgetEntry,
} from '@/components/layout/components/os-shell/os-widget-registry'
import { useOsWidgetStore } from '@/components/layout/components/os-shell/os-widget-store'
import { cn } from '@/lib/utils'

import { useDesktopWidgetsStore, type WidgetCell } from './desktop-widgets'

/**
 * 桌面小组件区（可拖动版）。
 *
 * 与旧壳同一套度量（列 7rem / 行 6.25rem / 列缝 0.25rem / 行缝 0.5rem），
 * 但位置由**落格坐标**决定，不再靠文档流 —— 这样才能拖动、换位、留空。
 *
 * 拖动只在「整理桌面」编辑态开放（`editing`）：平时组件里全是可点内容，
 * 整块可拖会把点击吃掉。编辑态下内容层 `pointer-events-none`，由外框接管指针，
 * 松手时就近吸附到格子。
 */
const COL_REM = 7
const ROW_REM = 6.25
const GAP_X_REM = 0.25
const GAP_Y_REM = 0.5
const COLUMNS = 3

const SPAN: Record<OsWidgetSize, { col: number; row: number }> = {
  '1x1': { col: 1, row: 1 },
  '2x1': { col: 2, row: 1 },
  '2x2': { col: 2, row: 2 },
  '3x2': { col: 3, row: 2 },
  '3x3': { col: 3, row: 3 },
}

/** 没有用户落格记录时，按注册表顺序在 3 列里顺排 */
function defaultCells(entries: OsWidgetEntry[]): Record<string, WidgetCell> {
  const cells: Record<string, WidgetCell> = {}
  let col = 0
  let row = 0
  for (const entry of entries) {
    const span = SPAN[entry.size]
    if (col + span.col > COLUMNS) {
      col = 0
      row += 1
    }
    cells[entry.id] = { col, row }
    col += span.col
    if (col >= COLUMNS) {
      col = 0
      row += 1
    }
  }
  return cells
}

const rem = (value: number) => `${value}rem`

function boxStyle(cell: WidgetCell, span: { col: number; row: number }) {
  return {
    left: `calc(${cell.col} * (${rem(COL_REM)} + ${rem(GAP_X_REM)}))`,
    top: `calc(${cell.row} * (${rem(ROW_REM)} + ${rem(GAP_Y_REM)}))`,
    width: `calc(${span.col} * ${rem(COL_REM)} + ${span.col - 1} * ${rem(GAP_X_REM)})`,
    height: `calc(${span.row} * ${rem(ROW_REM)} + ${span.row - 1} * ${rem(GAP_Y_REM)})`,
  }
}

export function AppWidgetBoard(props: { editing: boolean }) {
  const boardRef = useRef<HTMLDivElement>(null)
  const hidden = useOsWidgetStore((state) => state.hidden)
  const positions = useDesktopWidgetsStore((state) => state.positions)
  const setPosition = useDesktopWidgetsStore((state) => state.setPosition)
  const [drag, setDrag] = useState<{
    id: string
    dx: number
    dy: number
  } | null>(null)

  const visible = useMemo(
    () => OS_WIDGETS.filter((entry) => !hidden[entry.id]),
    [hidden]
  )
  const defaults = useMemo(() => defaultCells(OS_WIDGETS), [])
  const cells = visible.map((entry) => ({
    entry,
    cell: positions[entry.id] ?? defaults[entry.id] ?? { col: 0, row: 0 },
  }))
  const rows = Math.max(
    1,
    ...cells.map(({ entry, cell }) => cell.row + SPAN[entry.size].row)
  )

  const boardHeight = `calc(${rows} * ${rem(ROW_REM)} + ${rows - 1} * ${rem(GAP_Y_REM)})`

  const startDrag =
    (entry: OsWidgetEntry, cell: WidgetCell) =>
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (!props.editing) return
      event.preventDefault()
      const startX = event.clientX
      const startY = event.clientY
      setDrag({ id: entry.id, dx: 0, dy: 0 })

      const onMove = (moveEvent: PointerEvent) => {
        setDrag({
          id: entry.id,
          dx: moveEvent.clientX - startX,
          dy: moveEvent.clientY - startY,
        })
      }
      const onUp = () => {
        window.removeEventListener('pointermove', onMove)
        window.removeEventListener('pointerup', onUp)
        window.removeEventListener('pointercancel', onUp)
        const board = boardRef.current
        const node = board?.querySelector<HTMLElement>(
          `[data-widget-id="${entry.id}"]`
        )
        if (board && node) {
          const boardRect = board.getBoundingClientRect()
          const rect = node.getBoundingClientRect()
          const rootFont =
            Number.parseFloat(
              getComputedStyle(document.documentElement).fontSize
            ) || 16
          const colStep = (COL_REM + GAP_X_REM) * rootFont
          const rowStep = (ROW_REM + GAP_Y_REM) * rootFont
          const span = SPAN[entry.size]
          const targetCol = Math.min(
            Math.max(Math.round((rect.left - boardRect.left) / colStep), 0),
            COLUMNS - span.col
          )
          const targetRow = Math.max(
            Math.round((rect.top - boardRect.top) / rowStep),
            0
          )
          if (targetCol !== cell.col || targetRow !== cell.row) {
            setPosition(entry.id, { col: targetCol, row: targetRow })
          }
        }
        setDrag(null)
      }

      window.addEventListener('pointermove', onMove)
      window.addEventListener('pointerup', onUp)
      window.addEventListener('pointercancel', onUp)
    }

  return (
    <div
      ref={boardRef}
      data-testid='app-widget-board'
      className={cn(
        'relative hidden shrink-0 self-start xl:block',
        props.editing &&
          'bg-muted/20 rounded-xl outline-1 outline-dashed outline-border'
      )}
      style={{
        width: `calc(${COLUMNS} * ${rem(COL_REM)} + ${COLUMNS - 1} * ${rem(GAP_X_REM)})`,
        height: boardHeight,
      }}
    >
      {cells.map(({ entry, cell }) => {
        const span = SPAN[entry.size]
        const dragging = drag?.id === entry.id
        return (
          <div
            key={entry.id}
            data-widget-id={entry.id}
            data-testid={`desktop-widget-${entry.id}`}
            onPointerDown={startDrag(entry, cell)}
            style={{
              ...boxStyle(cell, span),
              transform: dragging
                ? `translate(${drag.dx}px, ${drag.dy}px)`
                : undefined,
              zIndex: dragging ? 20 : undefined,
            }}
            className={cn(
              'absolute',
              props.editing &&
                'cursor-move touch-none ring-1 ring-primary/40 ring-dashed'
            )}
          >
            <div
              className={cn(
                'grid h-full w-full',
                props.editing && 'pointer-events-none'
              )}
              style={{
                gridTemplateColumns: `repeat(${span.col}, 1fr)`,
                gridTemplateRows: `repeat(${span.row}, 1fr)`,
              }}
            >
              <entry.Render />
            </div>
          </div>
        )
      })}
    </div>
  )
}
