// @muw-owned
import { useEffect, useRef } from 'react'

import { useAppWindowActive } from '@/app/app-window-active'

/** 旧 iframe 窗口壳在激活时发给内容页的消息类型（写死字面量，两边一致）。 */
const OS_WINDOW_ACTIVATED = 'os:window-activated'

/**
 * 窗口被切到前台时触发一次回调。
 *
 * 两种窗口壳都要照顾：
 * - 内联窗口（`app-window.tsx`，现在 `/next` 用的就是它）：从 `AppWindowActiveContext`
 *   拿 active，靠 false→true 的跳变触发。窗口最小化只改 display，React 树常驻，
 *   切回来时页面不会重挂载 ⇒ 不主动重拉就一直是旧快照。
 * - iframe 窗口（旧 `os-shell`）：宿主激活时 postMessage 通知。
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

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      const type = (event.data as { type?: string } | null)?.type
      if (type !== OS_WINDOW_ACTIVATED) return
      handler.current()
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [])
}
