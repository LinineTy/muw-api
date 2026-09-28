// @muw-owned

import { useIsMobile } from '@/hooks/use-mobile'

import { DesktopShell } from './desktop-shell'
import { MobileShell } from './mobile-shell'

/**
 * 外壳选择：窄屏走单窗口形态，其余走多窗口。
 *
 * 两者用的是同一份实例列表与同一套地址语义（`?app=`），差别只在
 * 「同时可见几个」—— 桌面 / 平板多窗口，手机单窗口 + 最近任务。
 */
export function AppShell() {
  const isMobile = useIsMobile()
  return isMobile ? <MobileShell /> : <DesktopShell />
}
