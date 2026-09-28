// @muw-owned
/* eslint-disable react-refresh/only-export-components -- context 与它的 hook 同文件是项目既有惯例 */

import { createContext, useContext, type ReactNode } from 'react'

/**
 * 应用实例上下文。
 *
 * 壳里的每个窗口 / 每个最近任务条目都是一个「应用实例」；实例内部复用
 * 同一份 routeTree（memory history），因此布局层需要据此判断自己是否
 * 正被实例承载 —— 是则只透传内容，不再渲染站点骨架。
 */
export type AppInstanceState = {
  /** 实例 id（同一应用多开时用于区分） */
  id: string
  /** 应用 id（清单里的 `AppEntry.id`） */
  appId: string
}

const AppInstanceContext = createContext<AppInstanceState | null>(null)

export function AppInstanceProvider(props: {
  value: AppInstanceState
  children: ReactNode
}) {
  return (
    <AppInstanceContext.Provider value={props.value}>
      {props.children}
    </AppInstanceContext.Provider>
  )
}

/** 当前渲染是否发生在应用实例内部；主层为 null */
export function useAppInstanceState(): AppInstanceState | null {
  return useContext(AppInstanceContext)
}

/** 布局层用：实例内为 true（据此跳过站点骨架） */
export function useInAppInstance(): boolean {
  return useContext(AppInstanceContext) !== null
}
