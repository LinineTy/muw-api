// @muw-owned

import { AnimatedOutlet } from '@/components/page-transition'

type AuthenticatedLayoutProps = {
  children?: React.ReactNode
}

/**
 * 登录后布局：**只出内容**，不再决定挂哪个壳。
 *
 * 壳（桌面 / 手机）由 `/next` 路由自己挂（`routes/_authenticated/next/route.tsx`），
 * 控制台其余路径一律重定向回壳里对应的应用（见 `routes/_authenticated/route.tsx`）。
 *
 * 旧的多窗口 iframe 壳与它的站点骨架已退场 —— 它当年就是靠这里一次 pathname 分支
 * 挂上的：navigate 到公开页时地址先变、目标路由还没解析完，布局已经按目标地址
 * 重算分支，于是从新壳闪回旧桌面（慢网下能停好几秒）。
 */
export function AuthenticatedLayout(props: AuthenticatedLayoutProps) {
  return <>{props.children ?? <AnimatedOutlet />}</>
}
