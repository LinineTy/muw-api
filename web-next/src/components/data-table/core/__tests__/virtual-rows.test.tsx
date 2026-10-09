// @muw-owned
import { getCoreRowModel, useReactTable } from '@tanstack/react-table'
import { render } from '@testing-library/react'
import { expect, it } from 'vitest'

import { DataTableView } from '../data-table-view'
import { computeVirtualWindow, medianRowHeight } from '../virtual-rows'

const rows = Array.from({ length: 100 }, (_, index) => ({ id: index + 1 }))

function Fixture(props: { virtualized?: boolean; count?: number }) {
  const table = useReactTable({
    data: rows.slice(0, props.count ?? rows.length),
    columns: [{ accessorKey: 'id' }],
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <DataTableView
      table={table}
      splitHeader
      virtualized={props.virtualized}
      virtualRowHeight={40}
    />
  )
}

function renderedRows(container: HTMLElement) {
  return container.querySelectorAll('tbody > tr:not([data-virtual-spacer])')
    .length
}

function spacerRows(container: HTMLElement) {
  return container.querySelectorAll('tbody > tr[data-virtual-spacer]').length
}

it('window math: keeps the visible slice plus overscan, fills the rest with spacers', () => {
  const window = computeVirtualWindow({
    count: 100,
    scrollTop: 40 * 50, // 第 50 行
    viewportHeight: 400, // 10 行
    rowHeight: 40,
    overscan: 6,
  })
  expect(window.startIndex).toBe(44)
  expect(window.endIndex).toBe(67)
  expect(window.topHeight).toBe(44 * 40)
  expect(window.bottomHeight).toBe((100 - 67) * 40)
})

it('window math: clamps at both ends', () => {
  expect(
    computeVirtualWindow({
      count: 3,
      scrollTop: 0,
      viewportHeight: 400,
      rowHeight: 40,
    })
  ).toEqual({ startIndex: 0, endIndex: 3, topHeight: 0, bottomHeight: 0 })
  const tail = computeVirtualWindow({
    count: 100,
    scrollTop: 100 * 40, // 滚过头
    viewportHeight: 400,
    rowHeight: 40,
    overscan: 6,
  })
  expect(tail.endIndex).toBe(100)
  expect(tail.bottomHeight).toBe(0)
  expect(tail.startIndex).toBeLessThan(100)
})

it('window math: empty list renders nothing', () => {
  expect(
    computeVirtualWindow({
      count: 0,
      scrollTop: 0,
      viewportHeight: 400,
      rowHeight: 40,
    })
  ).toEqual({ startIndex: 0, endIndex: 0, topHeight: 0, bottomHeight: 0 })
})

it('row height: takes the median of measured rows', () => {
  expect(medianRowHeight([60, 60, 240, 58], 40)).toBe(60)
  expect(medianRowHeight([], 40)).toBe(40)
  expect(medianRowHeight([NaN, 0, -1], 40)).toBe(40)
})

it('renders every row when virtualization is off', () => {
  const { container } = render(<Fixture />)
  expect(renderedRows(container)).toBe(100)
  expect(spacerRows(container)).toBe(0)
})

it('renders only a slice (plus spacers) when virtualization is on', () => {
  const { container } = render(<Fixture virtualized />)
  const rendered = renderedRows(container)
  expect(rendered).toBeGreaterThan(0)
  expect(rendered).toBeLessThan(100)
  // 顶部占位为 0 时不渲染；底部那块把剩下的行撑起来（jsdom 无视口高度，窗口取 overscan 段）
  expect(spacerRows(container)).toBe(1)
  const spacerCell = container.querySelector(
    'tbody > tr[data-virtual-spacer] > td'
  ) as HTMLElement | null
  expect(Number.parseInt(spacerCell?.style.height ?? '0', 10)).toBeGreaterThan(
    0
  )
})
