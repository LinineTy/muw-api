// @muw-owned

import { useNavigate, useSearch } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'

import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'

/**
 * 外层地址与实例列表的同步。
 *
 * - 首次进入：先恢复上次那批实例，再按地址里的 `?app=` 聚焦。只做前者会丢掉
 *   「地址里那个之外还开着的窗口」，只做后者则整批都丢。
 * - 之后：地址跟随当前聚焦的应用 —— 深链、分享、刷新都只认这一个参数。
 *
 * 桌面与手机外壳共用：两边差别只在「同时显示几个」，地址语义完全一致。
 */
export function useShellRouting() {
  const navigate = useNavigate()
  const { app: linkedAppId } = useSearch({ from: '/_authenticated/next/' })
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const restoreFromSession = useAppInstancesStore(
    (state) => state.restoreFromSession
  )
  const initialized = useRef(false)

  const activeAppId = instances.find((item) => item.id === activeId)?.appId

  useEffect(() => {
    if (initialized.current) return
    initialized.current = true
    restoreFromSession()
    const linked = linkedAppId ? getApp(linkedAppId) : undefined
    if (linked) {
      useAppInstancesStore
        .getState()
        .openApp(linked.id, { path: linked.entryPath, title: linked.title })
    }
  }, [linkedAppId, restoreFromSession])

  useEffect(() => {
    if (!activeAppId || linkedAppId === activeAppId) return
    void navigate({ to: '/next', search: { app: activeAppId }, replace: true })
  }, [activeAppId, linkedAppId, navigate])
}
