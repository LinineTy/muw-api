// @muw-owned

import { useAppInstanceState } from './instance-context'
import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'

/**
 * 平铺内部路径 `/next/app/<appId>` 的渲染体：把该功能的组件渲染出来。
 *
 * 这是**实例内部**的地址 —— 窗口里跑的那份 memory history 用它，浏览器地址栏看不到。
 * 主层的 `/next*` 由布局层整个交给外壳（AppShell），不会走到这儿。
 */
export function AppFlatView(props: { appId: string }) {
  const instance = useAppInstanceState()
  const app = getApp(props.appId)
  if (!app) return null
  const Component = app.component
  const path = `/next/app/${app.id}`
  return (
    <Component
      instanceId={instance?.id ?? ''}
      params={{}}
      setTitle={(title) => {
        if (!instance) return
        useAppInstancesStore.getState().syncPath(instance.id, path, title)
      }}
    />
  )
}
