import { describe, expect, test } from 'vitest'

import { mergeCreatedRedemptions } from '../utils'

type Row = { id: number }

describe('mergeCreatedRedemptions', () => {
  test('新建行插到页首并累加总数', () => {
    const prev = {
      items: [{ id: 3 }, { id: 2 }, { id: 1 }] as Row[],
      total: 3,
    }
    const merged = mergeCreatedRedemptions(prev, [{ id: 4 }] as Row[])
    expect(merged?.items.map((row) => row.id)).toEqual([4, 3, 2])
    expect(merged?.total).toBe(4)
  })

  test('同一行已存在时按 id 去重（刷新先到也不会重复）', () => {
    const prev = { items: [{ id: 4 }, { id: 3 }] as Row[], total: 2 }
    expect(mergeCreatedRedemptions(prev, [{ id: 4 }] as Row[])).toBe(prev)
  })

  test('没有缓存页或没有新行时原样返回', () => {
    expect(
      mergeCreatedRedemptions(undefined, [{ id: 1 }] as Row[])
    ).toBeUndefined()
    const prev = { items: [{ id: 1 }] as Row[], total: 1 }
    expect(mergeCreatedRedemptions(prev, [])).toBe(prev)
  })

  test('超出页大小时丢弃最旧一行', () => {
    const prev = { items: [{ id: 2 }, { id: 1 }] as Row[], total: 2 }
    const merged = mergeCreatedRedemptions(prev, [{ id: 3 }] as Row[])
    expect(merged?.items.map((row) => row.id)).toEqual([3, 2])
  })
})
