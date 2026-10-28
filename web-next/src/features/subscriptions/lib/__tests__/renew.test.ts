// @muw-owned
import { describe, expect, it } from 'vitest'

import { renewBlocker } from '../renew'

function plan(overrides: Record<string, unknown> = {}) {
  return {
    id: 1,
    title: 'plan',
    duration_unit: 'month',
    duration_value: 1,
    ...overrides,
  } as never
}

describe('renewBlocker', () => {
  it('allow_renew 缺失或为 true 时按允许处理', () => {
    expect(renewBlocker(plan())).toBeNull()
    expect(renewBlocker(plan({ allow_renew: true }))).toBeNull()
  })

  it('停止续费优先于时长判定', () => {
    expect(renewBlocker(plan({ allow_renew: false }))).toBe('stopped')
    expect(
      renewBlocker(
        plan({ allow_renew: false, duration_unit: 'hour', duration_value: 1 })
      )
    ).toBe('stopped')
  })

  it('有效期 24 小时及以内只禁自动续费', () => {
    expect(
      renewBlocker(plan({ duration_unit: 'hour', duration_value: 24 }))
    ).toBe('shortAutoRenew')
    expect(
      renewBlocker(plan({ duration_unit: 'day', duration_value: 1 }))
    ).toBe('shortAutoRenew')
    expect(
      renewBlocker(plan({ duration_unit: 'custom', custom_seconds: 3600 }))
    ).toBe('shortAutoRenew')
  })

  it('超过 24 小时不拦', () => {
    expect(
      renewBlocker(plan({ duration_unit: 'day', duration_value: 2 }))
    ).toBeNull()
    expect(
      renewBlocker(plan({ duration_unit: 'day', duration_value: 31 }))
    ).toBeNull()
  })

  it('没有套餐信息时不拦', () => {
    expect(renewBlocker(null)).toBeNull()
    expect(renewBlocker(undefined)).toBeNull()
  })
})
