// @muw-owned

import { useEffect } from 'react'

import { isShellExemptUrl } from '@/components/layout/components/os-shell/os-open'

import { useAppInstancesStore } from './instance-store'
import { matchAppByLegacyPath } from './manifest'

/** 旧壳留出的开窗入口：全局组件（快速导航 / 头像菜单 / 消息 / 磁贴）都用它交出跳转 */
type ShellOpenWindowBridge = (url: string) => boolean

/**
 * 把旧壳的「开窗」入口接到新壳上。
 *
 * 旧壳里那些全局入口统一调用 `window.__osShellOpenWindow(url)`，返回 false 表示
 * 宿主不接管（设置页、协议端点、独立页交回路由）。新壳装上这个桥之后，同一批
 * 组件不用改一行就能在新壳里"开应用"而不是跳页面。
 */
export function useShellBridge() {
  const openApp = useAppInstancesStore((state) => state.openApp)

  useEffect(() => {
    const host = window as unknown as {
      __osShellOpenWindow?: ShellOpenWindowBridge
    }
    const previous = host.__osShellOpenWindow

    host.__osShellOpenWindow = (url) => {
      if (isShellExemptUrl(url)) return false
      const pathname = url.split('?')[0]
      const app = matchAppByLegacyPath(pathname)
      if (!app) return false
      openApp(app.id, { path: url, title: app.title })
      return true
    }

    return () => {
      host.__osShellOpenWindow = previous
    }
  }, [openApp])
}
