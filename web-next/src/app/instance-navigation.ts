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

/**
 * 实例内跳转的落点判据（纯函数，便于单独验证）。
 *
 * - 目标不属于任何应用（详情页、二级页）：留在本实例
 * - 目标属于当前应用：留在本实例
 * - 目标属于别的应用：交壳切过去
 */
export function resolveInstanceNavigation(
  href: string,
  currentAppId: string
): InstanceNavigationDecision {
  const pathname = href.split(/[?#]/)[0]
  const target = matchAppByLegacyPath(pathname)
  if (!target || target.id === currentAppId) return { kind: 'stay' }
  return { kind: 'switch', app: target }
}
