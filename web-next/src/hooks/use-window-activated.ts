// @muw-owned
import { useEffect, useRef } from 'react'

import { useAppWindowActive } from '@/app/app-window-active'

/**
 * 窗口被切到前台时触发一次回调。
 *
 * 窗口（`app-window.tsx`）从 `AppWindowActiveContext` 拿 active，靠 false→true 的
 * 跳变触发。窗口最小化只改 display，React 树常驻，切回来时页面不会重挂载 ⇒
 * 不主动重拉就一直是旧快照。
 *
 * 首次挂载不触发（那次页面自己会取数），不在窗口里时也永远不触发。
 */
export function useWindowActivated(callback: () => void) {
  const active = useAppWindowActive()
  const previous = useRef(active)
  const handler = useRef(callback)
  handler.current = callback

  useEffect(() => {
    if (active && !previous.current) {
      handler.current()
    }
    previous.current = active
  }, [active])
}
