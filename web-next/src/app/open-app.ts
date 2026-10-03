// @muw-owned

import { useAppInstancesStore } from './instance-store'
import type { AppEntry } from './types'

/** 打开应用：已有同应用实例则切过去，否则新建 */
export function useOpenApp() {
  const openApp = useAppInstancesStore((s) => s.openApp)
  return (app: AppEntry) =>
    openApp(app.id, { path: app.entryPath, title: app.title })
}
