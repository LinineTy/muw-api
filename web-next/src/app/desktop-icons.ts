// @muw-owned

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

/**
 * 桌面图标：从抽屉右键「添加到桌面」放上来的应用。
 *
 * 与窗口位置、小组件显隐同级 —— 属于**本机桌面偏好**，存浏览器本地，不占后端字段；
 * 换浏览器/清缓存回到默认那一组。
 */
const DEFAULT_ICONS = ['chat', 'wallet', 'keys', 'usage-logs']

type DesktopIconsStore = {
  /** 桌面图标的应用 id，数组顺序 = 桌面排列顺序 */
  ids: string[]
  add: (id: string) => void
  remove: (id: string) => void
}

export const useDesktopIconsStore = create<DesktopIconsStore>()(
  persist(
    (set, get) => ({
      ids: DEFAULT_ICONS,
      add: (id) => {
        const { ids } = get()
        if (ids.includes(id)) return
        set({ ids: [...ids, id] })
      },
      remove: (id) => set({ ids: get().ids.filter((item) => item !== id) }),
    }),
    {
      name: 'app-desktop-icons',
      partialize: (state) => ({ ids: state.ids }),
    }
  )
)
