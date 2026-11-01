// @muw-owned

import { useNavigate } from '@tanstack/react-router'
import { useEffect } from 'react'

import { isShellExemptUrl } from '@/components/layout/components/shell/open'

import { useAppInstancesStore } from './instance-store'
import { matchAppByLegacyPath } from './manifest'

/** 开窗入口：全局组件（快速导航 / 头像菜单 / 消息 / 状态栏）都用它交出跳转 */
type ShellOpenWindowBridge = (url: string) => boolean

/** 主层导航入口：窗口要离开时（公开页 / 桌面壳 / 协议端点）由它接手 */
type ShellNavigateBridge = (href: string) => void

/**
 * 把全局入口的「开窗」交到壳的实例列表上。
 *
 * 这些全局入口统一调用 `window.__shellOpenWindow(url)`，返回 false 表示宿主不
 * 接管（协议端点、独立页交回路由）。接上桥之后，同一批组件开应用而不是跳页面。
 */
export function useShellBridge() {
  const openApp = useAppInstancesStore((state) => state.openApp)
  const navigate = useNavigate()

  useEffect(() => {
    const host = window as unknown as {
      __shellOpenWindow?: ShellOpenWindowBridge
      __shellNavigate?: ShellNavigateBridge
    }
    const previous = host.__shellOpenWindow
    const previousNavigate = host.__shellNavigate
    host.__shellNavigate = (href) => navigate({ to: href } as never)

    host.__shellOpenWindow = (url) => {
      if (isShellExemptUrl(url)) return false
      const pathname = url.split('?')[0]
      const app = matchAppByLegacyPath(pathname)
      if (!app) return false
      openApp(app.id, { path: url, title: app.title })
      return true
    }

    return () => {
      host.__shellOpenWindow = previous
      host.__shellNavigate = previousNavigate
    }
  }, [openApp, navigate])
}
