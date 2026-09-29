// @muw-owned

import { describe, expect, test } from 'vitest'

import { clampCell, measureGrid, resolveLayout } from '../desktop-layout'

/** 4 列 × 3 行的格子：列宽 7rem+0.25、行高 6.25rem+0.5（根字号 16px） */
const metrics = measureGrid(4 * 116 - 4, 3 * 108 - 8, 16)

function overlapsAny(
  cells: Array<{ col: number; row: number; col2: number; row2: number }>
) {
  for (let i = 0; i < cells.length; i += 1) {
    for (let j = i + 1; j < cells.length; j += 1) {
      const a = cells[i]
      const b = cells[j]
      const apart =
        a.col + a.col2 <= b.col ||
        b.col + b.col2 <= a.col ||
        a.row + a.row2 <= b.row ||
        b.row + b.row2 <= a.row
      if (!apart) return true
    }
  }
  return false
}

describe('measureGrid', () => {
  test('按落尺寸算出列数与行数', () => {
    expect(metrics.cols).toBe(4)
    expect(metrics.rows).toBe(3)
    expect(metrics.colW).toBe(112)
    expect(metrics.rowH).toBe(100)
  })
})

describe('resolveLayout', () => {
  test('把条目放到被占的格子上时，原来那个被挤到最近空位（谁也不重叠）', () => {
    const items = [
      { key: 'app:a', span: { col: 1, row: 1 } },
      { key: 'app:b', span: { col: 1, row: 1 } },
    ]
    const cells = resolveLayout(
      items,
      { 'app:a': { col: 2, row: 0 }, 'app:b': { col: 2, row: 0 } },
      metrics
    )
    expect(cells['app:b']).toEqual({ col: 2, row: 0 })
    expect(cells['app:a']).not.toEqual({ col: 2, row: 0 })
    expect(
      overlapsAny([
        { ...cells['app:a'], col2: 1, row2: 1 },
        { ...cells['app:b'], col2: 1, row2: 1 },
      ])
    ).toBe(false)
  })

  test('被挤开的卡片优先往右让位，而不是弹回左上角', () => {
    const items = [
      { key: 'app:a', span: { col: 1, row: 1 } },
      { key: 'app:b', span: { col: 1, row: 1 } },
    ]
    const cells = resolveLayout(
      items,
      { 'app:a': { col: 1, row: 1 }, 'app:b': { col: 1, row: 1 } },
      metrics
    )
    expect(cells['app:b']).toEqual({ col: 1, row: 1 })
    expect(cells['app:a']).toEqual({ col: 2, row: 1 })
  })

  test('没有落格的条目：图标列优先贴左，组件从右往左贴右', () => {
    const items = [
      {
        key: 'widget:wide',
        span: { col: 3, row: 2 },
        region: 'right' as const,
      },
      { key: 'app:x', span: { col: 1, row: 1 }, region: 'left' as const },
    ]
    const cells = resolveLayout(items, {}, metrics)
    expect(cells['widget:wide']).toEqual({ col: 1, row: 0 })
    expect(cells['app:x']).toEqual({ col: 0, row: 0 })
  })

  test('列优先：图标一列排满再排下一列', () => {
    const items = Array.from({ length: 5 }, (_, index) => ({
      key: `app:${index}`,
      span: { col: 1, row: 1 },
      region: 'left' as const,
    }))
    const cells = resolveLayout(items, {}, metrics)
    expect(cells['app:0']).toEqual({ col: 0, row: 0 })
    expect(cells['app:2']).toEqual({ col: 0, row: 2 })
    expect(cells['app:3']).toEqual({ col: 1, row: 0 })
  })

  test('混排多条目后整体不重叠', () => {
    const items = [
      { key: 'widget:system', span: { col: 2, row: 1 } },
      { key: 'widget:notices', span: { col: 3, row: 2 } },
      { key: 'app:a', span: { col: 1, row: 1 } },
      { key: 'app:b', span: { col: 1, row: 1 } },
      { key: 'app:c', span: { col: 1, row: 1 } },
    ]
    const cells = resolveLayout(
      items,
      { 'app:a': { col: 0, row: 0 }, 'app:b': { col: 0, row: 0 } },
      metrics
    )
    expect(
      overlapsAny(
        items.map((item) => ({
          ...cells[item.key],
          col2: item.span.col,
          row2: item.span.row,
        }))
      )
    ).toBe(false)
  })
})

describe('clampCell', () => {
  test('落格不越界', () => {
    expect(clampCell({ col: 9, row: 9 }, { col: 2, row: 1 }, metrics)).toEqual({
      col: 2,
      row: 2,
    })
    expect(
      clampCell({ col: -3, row: -1 }, { col: 1, row: 1 }, metrics)
    ).toEqual({
      col: 0,
      row: 0,
    })
  })
})
