// @muw-owned
import { describe, expect, it } from 'vitest'

import {
  getModuleAccessFromStatus,
  parseHeaderNavModules,
} from '@/lib/nav-modules'

/**
 * 模型健康与模型广场/排行榜同款门槛：默认启用且要求登录，运营可在
 * 「设置 → 顶部导航」里关掉入口或放开登录要求。
 */
describe('model health header-nav module', () => {
  it('defaults to enabled with login required', () => {
    const parsed = parseHeaderNavModules(null)
    expect(parsed.modelHealth).toEqual({
      enabled: true,
      requireAuth: true,
      hideEntry: false,
    })
  })

  it('keeps login required when the legacy boolean form disables it', () => {
    const parsed = parseHeaderNavModules({ modelHealth: false })
    expect(parsed.modelHealth).toEqual({
      enabled: false,
      requireAuth: true,
      hideEntry: false,
    })
  })

  it('parses the full access object', () => {
    const parsed = parseHeaderNavModules({
      modelHealth: { enabled: true, requireAuth: false },
    })
    expect(parsed.modelHealth).toEqual({
      enabled: true,
      requireAuth: false,
      hideEntry: false,
    })
  })

  it('exposes the module to guards through status', () => {
    const access = getModuleAccessFromStatus(
      {
        HeaderNavModules: {
          modelHealth: { enabled: true, requireAuth: false },
        },
      },
      'modelHealth'
    )
    expect(access).toEqual({
      enabled: true,
      requireAuth: false,
      hideEntry: false,
    })
  })
})
