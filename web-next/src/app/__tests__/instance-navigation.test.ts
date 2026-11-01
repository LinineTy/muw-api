// @muw-owned

import { describe, expect, it } from 'vitest'

import {
  isShellLevelHref,
  resolveInstanceNavigation,
} from '../instance-navigation'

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

  it('共用同一批地址的兄弟应用按最长命中认（任务日志 ↔ 使用日志）', () => {
    // usage-logs 声明了 /usage-logs/common、task-logs 声明了 /usage-logs/task：
    // 任务日志实例里跳到自己的地址必须判成"留在本实例"，否则两个实例互相开、路由递归
    expect(resolveInstanceNavigation('/usage-logs/task', 'task-logs')).toEqual({
      kind: 'stay',
    })
    const decision = resolveInstanceNavigation('/usage-logs/task', 'usage-logs')
    expect(decision.kind).toBe('switch')
    if (decision.kind === 'switch') {
      expect(decision.app.id).toBe('task-logs')
    }
    expect(
      resolveInstanceNavigation('/usage-logs/common', 'usage-logs')
    ).toEqual({
      kind: 'stay',
    })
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
    expect(resolveInstanceNavigation('/oauth/consent?state=x', 'keys')).toEqual(
      {
        kind: 'stay',
      }
    )
  })
})

describe('整页级目标不进窗口', () => {
  it('首页 / 桌面壳自己 / 独立页都算整页级', () => {
    expect(isShellLevelHref('/')).toBe(true)
    expect(isShellLevelHref('/next')).toBe(true)
    expect(isShellLevelHref('/next/app/keys')).toBe(true)
    expect(isShellLevelHref('/console')).toBe(true)
    expect(isShellLevelHref('/model-health')).toBe(true)
    expect(isShellLevelHref('/model-health/detail?x=1')).toBe(true)
  })

  it('控制台页面与认证流程都不算（认证流程算进去会与重定向成环）', () => {
    expect(isShellLevelHref('/keys')).toBe(false)
    expect(isShellLevelHref('/channels/123')).toBe(false)
    expect(isShellLevelHref('/sign-in')).toBe(false)
    expect(isShellLevelHref('/system-settings/models/global')).toBe(false)
  })

  it('实例内跳到整页级目标时交壳离开，而不是自己渲染', () => {
    expect(resolveInstanceNavigation('/', 'keys')).toEqual({
      kind: 'leave',
      href: '/',
    })
    expect(resolveInstanceNavigation('/next', 'keys')).toEqual({
      kind: 'leave',
      href: '/next',
    })
  })
})
