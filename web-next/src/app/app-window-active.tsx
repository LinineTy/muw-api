// @muw-owned
import { createContext, useContext } from 'react'

/**
 * 「这个窗口现在是不是在最前面」。
 *
 * 窗口内容不再用 iframe 承载（见 `app-window.tsx`），最小化只改 display、React 树留在
 * 原处；也就是说切回某个窗口时页面**不会重挂载**、浏览器也不会补发 focus —— 展示服务端
 * 状态的卡片就会停在打开那一刻（买完订阅回钱包还写着「无订阅」）。
 * AppWindow 把 store 里的 activeId 比较结果放进这个 context，页面据此自己决定要不要重拉。
 *
 * 不在窗口里（如独立页 / 移动端 / 关闭前的瞬时渲染）默认 `true`：视为"一直可见"，
 * 由页面自己的挂载逻辑负责第一次取数。
 */
const AppWindowActiveContext = createContext(true)

export function AppWindowActiveProvider(props: {
  active: boolean
  children: React.ReactNode
}) {
  return (
    <AppWindowActiveContext.Provider value={props.active}>
      {props.children}
    </AppWindowActiveContext.Provider>
  )
}

// eslint-disable-next-line react-refresh/only-export-components -- 上下文与消费 hook 同文件是这里的设计
export function useAppWindowActive() {
  return useContext(AppWindowActiveContext)
}
