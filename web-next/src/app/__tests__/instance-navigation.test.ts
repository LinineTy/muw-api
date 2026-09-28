// @muw-owned

import { describe, expect, it } from 'vitest'

import { resolveInstanceNavigation } from '../instance-navigation'

describe('实例内跳转的落点判据', () => {
  it('目标是当前应用（含子路径与查询串）时留在本实例', () => {
    expect(resolveInstanceNavigation('/channels', 'channels')).toEqual({
      kind: 'stay',
    })
    expect(resolveInstanceNavigation('/channels/123', 'channels')).toEqual({
      kind: 'stay',
    })
    expect(
      resolveInstanceNavigation('/usage-logs/common?page=2', 'usage-logs')
    ).toEqual({ kind: 'stay' })
  })

  it('目标属于别的应用时交壳切换', () => {
    const decision = resolveInstanceNavigation('/keys', 'channels')
    expect(decision.kind).toBe('switch')
    if (decision.kind === 'switch') {
      expect(decision.app.id).toBe('keys')
    }
  })

  it('同模块下的兄弟应用各算各的（渠道 ↔ 账户）', () => {
    const decision = resolveInstanceNavigation('/accounts', 'channels')
    expect(decision.kind).toBe('switch')
    if (decision.kind === 'switch') {
      expect(decision.app.id).toBe('accounts')
    }
  })

  it('不属于任何应用的路径留在本实例（详情页 / 二级页）', () => {
    expect(resolveInstanceNavigation('/totally-unknown', 'keys')).toEqual({
      kind: 'stay',
    })
    expect(resolveInstanceNavigation('/oauth/consent?state=x', 'keys')).toEqual({
      kind: 'stay',
    })
  })
})
