// @muw-owned

import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'

import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'

/** 壳自己的前缀：功能平铺在它底下，一级一条路径 */
export const SHELL_BASE = '/next/app'

/** 从地址里读功能 id：`/next/app/<appId>` 时是那个 id，桌面态是 undefined */
export function readShellAppId(pathname: string): string | undefined {
  const rest = pathname.startsWith(`${SHELL_BASE}/`)
    ? pathname.slice(SHELL_BASE.length + 1)
    : ''
  const id = rest.replace(/\/+$/, '')
  return id.length > 0 ? decodeURIComponent(id) : undefined
}

/**
 * 外层地址与实例列表的同步。
 *
 * 地址形态（平铺、一级）：`/next/app` 是桌面态，`/next/app/<appId>` 是某个功能。
 * 页面内部的 tab 不进地址 —— 那是组件自己的状态，不存在"深链到某个 tab"。
 *
 * - 首次进入：先恢复上次那批实例，再按地址聚焦功能（只做前者会丢掉"地址里那个
 *   之外还开着的窗口"）
 * - 地址 → 实例：后退/前进、手敲地址、分享链接都走这里；地址里是未知功能就回桌面
 * - 实例 → 地址：聚焦哪个功能，地址就是它的平铺路径（关掉 / 最小化到无聚焦时回桌面）
 */
export function useShellRouting() {
  const navigate = useNavigate()
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })
  const linkedAppId = readShellAppId(pathname)
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const restoreFromSession = useAppInstancesStore(
    (state) => state.restoreFromSession
  )
  const initialized = useRef(false)
  /** 上一次同步过的功能：只有"聚焦的功能变了"才写地址，免得跟后退/前进打架 */
  const syncedAppId = useRef<string | undefined>(undefined)

  const activeAppId = instances.find((item) => item.id === activeId)?.appId

  const focusApp = (appId: string) => {
    const app = getApp(appId)
    if (!app) return false
    useAppInstancesStore
      .getState()
      .openApp(app.id, { path: app.entryPath, title: app.title })
    return true
  }

  useEffect(() => {
    if (initialized.current) return
    initialized.current = true
    restoreFromSession()
    if (linkedAppId && focusApp(linkedAppId)) {
      syncedAppId.current = linkedAppId
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // 地址 → 实例
  useEffect(() => {
    if (!linkedAppId) return
    if (linkedAppId === activeAppId) return
    if (!focusApp(linkedAppId)) {
      void navigate({ to: SHELL_BASE, replace: true })
      return
    }
    syncedAppId.current = linkedAppId
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [linkedAppId, activeAppId, navigate])

  // 实例 → 地址
  useEffect(() => {
    if (syncedAppId.current === activeAppId) return
    syncedAppId.current = activeAppId
    const target = activeAppId
      ? `${SHELL_BASE}/${encodeURIComponent(activeAppId)}`
      : SHELL_BASE
    if (pathname !== target) void navigate({ to: target, replace: true })
  }, [activeAppId, pathname, navigate])
}
