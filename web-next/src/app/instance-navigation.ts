// @muw-owned

import { matchAppByLegacyPath } from './manifest'
import type { AppEntry } from './types'

/**
 * 壳注入给实例的路由裁决能力。
 *
 * 实例内部仍是普通路由（memory history），页面里点链接、调 navigate 都落在
 * 实例自己的历史里。只有「目标不属于当前应用」时才需要壳介入：由壳决定是
 * 切到既有实例还是新开一个，实例这边取消这次导航、留在原地。
 */
export type AppInstanceRouting = {
  id: string
  /** 应用 id，对应清单的 `AppEntry.id` */
  appId: string
  /** 实例当前已渲染的地址（取消导航时退回原地用） */
  currentHref: () => string
  /**
   * 请求壳处理一次实例内跳转。
   *
   * @returns true 表示壳已接管（切应用 / 开新实例），实例须取消本次导航；
   *          false 表示目标仍在当前应用内，放行让实例自己导航。
   */
  requestNavigate: (href: string) => boolean
  /**
   * 离开窗口：目标要由主层渲染（公开页、桌面壳自己、协议端点）。
   *
   * 壳会关掉这个窗口，再把主层导航过去 —— 在窗口里渲染整页会套娃。
   */
  leave: (href: string) => void
}

export type InstanceNavigationDecision =
  | { kind: 'stay' }
  | { kind: 'switch'; app: AppEntry }
  /** 目标属于主层（公开页、桌面壳自己）：窗口承载不了，关窗 + 主层导航 */
  | { kind: 'leave'; href: string }

/**
 * 只能在主层渲染的路径：站点首页、桌面壳自己、独立页。
 *
 * 故意**不含**登录/注册这类认证流程 —— 未登录时实例会被重定向到 `/sign-in`，
 * 把认证流程也算进"离开"就会 leave → 回入口 → 再跳 `/sign-in` → 再 leave 成环。
 */
const SHELL_LEVEL_PATHS = ['/next', '/console', '/model-health'] as const

/** 这个地址是不是"整页级"的（窗口里渲染它就是把整页塞进窗口） */
export function isShellLevelHref(href: string): boolean {
  const pathname = href.split(/[?#]/)[0]
  if (pathname === '/') return true
  return SHELL_LEVEL_PATHS.some(
    (path) => pathname === path || pathname.startsWith(`${path}/`)
  )
}

/**
 * 实例内跳转的落点判据（纯函数，便于单独验证）。
 *
 * - 整页级目标（首页 / 桌面壳 / 独立页）：交主层，别把整页塞进窗口
 * - 目标不属于任何应用（详情页、二级页）：留在本实例
 * - 目标属于当前应用：留在本实例
 * - 目标属于别的应用：交壳切过去
 */
export function resolveInstanceNavigation(
  href: string,
  currentAppId: string
): InstanceNavigationDecision {
  if (isShellLevelHref(href)) return { kind: 'leave', href }
  const pathname = href.split(/[?#]/)[0]
  const target = matchAppByLegacyPath(pathname)
  if (!target || target.id === currentAppId) return { kind: 'stay' }
  return { kind: 'switch', app: target }
}
