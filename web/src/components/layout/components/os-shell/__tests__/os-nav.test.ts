// @muw-owned
import { describe, expect, test } from 'vitest'

import { matchOsNavItem, type OsNavItem } from '../use-os-nav'

/**
 * 桌面壳导航匹配 · 窗口标题/图标全靠它
 *
 * 2026-09-13 截图：点 CPU/内存、请求数小组件开出的窗口标题是原始路径 `/dashboard`、
 * Dock 没图标 —— 小组件当时传的是分段页的 index stub（`/dashboard`、`/usage-logs`），
 * 匹配不到导航项就被兜成"标题 = url"。除小组件改指规范 URL 外，这里再加一层父路径兜底，
 * 让任何父路径入口都能落到该分区的默认页（标题/图标正常）。
 */
const ITEMS: OsNavItem[] = [
  { title: 'Overview', url: '/dashboard/overview', icon: () => null },
  {
    title: 'Dashboard',
    url: '/dashboard/models',
    aliases: ['/dashboard/flow', '/dashboard/users'],
    icon: () => null,
  },
  { title: 'Usage Logs', url: '/usage-logs/common', icon: () => null },
  { title: 'Audit Logs', url: '/usage-logs/audit', icon: () => null },
  {
    title: 'Task Logs',
    url: '/usage-logs/task',
    aliases: ['/usage-logs/drawing'],
    icon: () => null,
  },
  { title: 'Models', url: '/models/metadata', aliases: ['/models/vendors'] },
  { title: 'Accounts', url: '/accounts', icon: () => null },
]

describe('matchOsNavItem', () => {
  test('精确命中与子路径命中（最长前缀优先）', () => {
    expect(matchOsNavItem(ITEMS, '/accounts')?.title).toBe('Accounts')
    expect(matchOsNavItem(ITEMS, '/accounts/12/edit')?.title).toBe('Accounts')
    expect(matchOsNavItem(ITEMS, '/dashboard/overview')?.title).toBe('Overview')
  })

  test('父路径兜底：落到导航顺序里的第一个子项（= 分区默认页）', () => {
    expect(matchOsNavItem(ITEMS, '/dashboard')?.url).toBe('/dashboard/overview')
    expect(matchOsNavItem(ITEMS, '/usage-logs')?.url).toBe('/usage-logs/common')
    // 末尾斜杠同样兜得住
    expect(matchOsNavItem(ITEMS, '/dashboard/')?.url).toBe(
      '/dashboard/overview'
    )
  })

  test('别名地址认回所属应用（分区页不单独登记在导航里）', () => {
    // 任务日志的两个 tab：绘图日志靠 activeUrls 认到「任务日志」
    expect(matchOsNavItem(ITEMS, '/usage-logs/drawing')?.title).toBe(
      'Task Logs'
    )
    // 数据看板的分区页同理；别名命中要压过按父路径兜底拿到的「概览」
    expect(matchOsNavItem(ITEMS, '/dashboard/flow')?.title).toBe('Dashboard')
    expect(matchOsNavItem(ITEMS, '/dashboard/users')?.title).toBe('Dashboard')
    expect(matchOsNavItem(ITEMS, '/models/vendors')?.title).toBe('Models')
    // 别名同样吃子路径（详情页）
    expect(matchOsNavItem(ITEMS, '/dashboard/users/42')?.title).toBe(
      'Dashboard'
    )
    // 别名不参与父路径兜底：'/usage-logs' 仍落到导航顺序里的第一个子项
    expect(matchOsNavItem(ITEMS, '/usage-logs')?.url).toBe('/usage-logs/common')
  })

  test('不是任何导航项（含根路径）就不匹配 —— 标题仍由调用方兜成 url', () => {
    expect(matchOsNavItem(ITEMS, '/os-desktop')).toBeUndefined()
    expect(matchOsNavItem(ITEMS, '/')).toBeUndefined()
    expect(matchOsNavItem(ITEMS, '/accounts-old')).toBeUndefined()
  })
})

describe('matchOsNavItem · 带查询串的地址', () => {
  test('查询串与 hash 不参与匹配（窗口回填的地址会带上它们）', () => {
    expect(matchOsNavItem(ITEMS, '/accounts?page=2')?.title).toBe('Accounts')
    expect(matchOsNavItem(ITEMS, '/accounts/12/edit?tab=x')?.title).toBe(
      'Accounts'
    )
    expect(matchOsNavItem(ITEMS, '/usage-logs/common#logs')?.url).toBe(
      '/usage-logs/common'
    )
  })

  test('父路径兜底同样无视查询串', () => {
    expect(matchOsNavItem(ITEMS, '/dashboard?tab=overview')?.url).toBe(
      '/dashboard/overview'
    )
  })
})
