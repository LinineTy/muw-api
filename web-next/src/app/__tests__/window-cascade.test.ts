// @muw-owned

import { describe, expect, test } from 'vitest'

import { cascadeOffset } from '../window-cascade'

const VW = 1440
const VH = 900
const W = 1037
const H = 648

describe('cascadeOffset', () => {
  test('前 12 个窗口落位两两不同（旧实现第 7 个就压在第一个上）', () => {
    const seen = new Set<string>()
    for (let index = 0; index < 12; index += 1) {
      const { dx, dy } = cascadeOffset(index, VW, VH, W, H)
      seen.add(`${dx},${dy}`)
    }
    expect(seen.size).toBe(12)
  })

  test('落位总数随视口变化，且都不止 6 个', () => {
    const wide = cascadeOffset(0, 1920, 1080, 1382, 778).slots
    const narrow = cascadeOffset(0, 1280, 720, 922, 518).slots
    expect(narrow).toBeGreaterThan(6)
    expect(wide).toBeGreaterThan(narrow)
  })

  test('偏移不越出约定范围', () => {
    for (let index = 0; index < 60; index += 1) {
      const { dx, dy } = cascadeOffset(index, VW, VH, W, H)
      expect(Math.abs(dx)).toBeLessThanOrEqual(260)
      expect(Math.abs(dy)).toBeLessThanOrEqual(180)
    }
  })

  test('极端小视口下退化成单个落位，不产生 NaN', () => {
    const { dx, dy, slots } = cascadeOffset(3, 320, 480, 880, 520)
    expect(slots).toBe(1)
    expect(Number.isFinite(dx)).toBe(true)
    expect(Number.isFinite(dy)).toBe(true)
  })
})
