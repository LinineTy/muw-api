// @muw-owned

import { createFileRoute } from '@tanstack/react-router'

import { AppShell } from '@/app/app-shell'

/**
 * 外壳挂在**路由**上，不再由 `/_authenticated` 布局按地址分支决定。
 *
 * 旧写法把「挂哪个壳」写成布局里的一次 pathname 判断：navigate 到公开页时浏览器
 * 地址先变、目标路由还没解析完，布局已经按目标地址重算分支，于是就渲染成旧壳
 * 桌面（网速慢时能停好几秒）。挂在路由上以后，这棵树只随真正的 match 变化。
 */
export const Route = createFileRoute('/_authenticated/next')({
  component: AppShellRoute,
})

function AppShellRoute() {
  return <AppShell />
}
