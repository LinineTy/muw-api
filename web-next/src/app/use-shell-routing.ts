// @muw-owned

import { useNavigate, useSearch } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'

import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'
import type { AppEntry } from './types'

/** 外壳的地址：桌面态是 `/next`，聚焦某个功能时带 `?app=<id>` */
export const SHELL_HOME = '/next'

/** 功能在**实例内部**的平铺路径（一个功能一级，没有子路径） */
export function appInternalPath(app: Pick<AppEntry, 'id'>): string {
  return `/next/app/${app.id}`
}

/**
 * 外层地址与实例列表的同步。
 *
 * 地址语义只有两种：`/next`（桌面态）与 `/next?app=<id>`（聚焦哪个功能）。
 * 功能自身的平铺路径（`/next/app/<id>`）是**实例内部**的地址，不进浏览器地址栏；
 * 页面内部的 tab 更是组件自己的状态，哪一层都不进地址。
 *
 * - 首次进入：先恢复上次那批实例，再按 `?app=` 聚焦（只做前者会丢掉"地址里那个
 *   之外还开着的窗口"）
 * - 地址 → 实例：后退/前进、手敲、分享链接；未知 id 回桌面
 * - 实例 → 地址：只跟"聚焦的功能变了"走，免得跟后退/前进打架
 */
export function useShellRouting() {
  const navigate = useNavigate()
  const { app: linkedAppId, path: linkedPath } = useSearch({
    from: '/_authenticated/next/',
  })
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const restoreFromSession = useAppInstancesStore(
    (state) => state.restoreFromSession
  )
  const initialized = useRef(false)
  const syncedAppId = useRef<string | undefined>(undefined)
  /** 上一次处理过的地址参数：地址效应只在**地址变了**时动手，别跟"开新窗口"抢焦点 */
  const lastLinkedAppId = useRef<string | undefined>(undefined)

  const activeAppId = instances.find((item) => item.id === activeId)?.appId

  const focusApp = (appId: string, path?: string) => {
    const app = getApp(appId)
    if (!app) return false
    // 深链带来的 path 优先（如设置里的某一项）；否则用它自己的入口地址
    const deepLink = path && path.startsWith('/') ? path : undefined
    useAppInstancesStore.getState().openApp(app.id, {
      path: deepLink ?? app.entryPath,
      title: app.title,
      // 只有深链才把已打开的实例拽过去；普通「聚焦某个应用」保持它原位
      resetPath: Boolean(deepLink),
    })
    return true
  }

  useEffect(() => {
    if (initialized.current) return
    initialized.current = true
    restoreFromSession()
    lastLinkedAppId.current = linkedAppId
    if (linkedAppId && focusApp(linkedAppId, linkedPath)) {
      syncedAppId.current = linkedAppId
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // 地址 → 实例（只在地址本身变化时动手：后退/前进、手敲、分享链接）
  useEffect(() => {
    if (lastLinkedAppId.current === linkedAppId) return
    lastLinkedAppId.current = linkedAppId
    if (!linkedAppId) return
    if (linkedAppId === activeAppId) return
    if (!focusApp(linkedAppId, linkedPath)) {
      void navigate({ to: SHELL_HOME, replace: true })
      return
    }
    syncedAppId.current = linkedAppId
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [linkedAppId, activeAppId, navigate])

  // 实例 → 地址
  useEffect(() => {
    if (syncedAppId.current === activeAppId) return
    syncedAppId.current = activeAppId
    void navigate({
      to: SHELL_HOME,
      search: activeAppId ? { app: activeAppId } : {},
      replace: true,
    })
  }, [activeAppId, navigate])
}
