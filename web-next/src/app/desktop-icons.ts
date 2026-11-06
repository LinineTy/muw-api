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
  /** 桌面图标的应用 id，数组顺序 = 桌面排列顺序（手机主页直接按它排） */
  ids: string[]
  add: (id: string) => void
  remove: (id: string) => void
  /** 换位：把某个图标挪到目标下标（手机主页整理用，顺手也就成了桌面缺省落位顺序） */
  move: (id: string, toIndex: number) => void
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
      move: (id, toIndex) => {
        const { ids } = get()
        const from = ids.indexOf(id)
        if (from < 0) return
        const to = Math.max(0, Math.min(toIndex, ids.length - 1))
        if (from === to) return
        const next = ids.slice()
        next.splice(from, 1)
        next.splice(to, 0, id)
        set({ ids: next })
      },
    }),
    {
      name: 'app-desktop-icons',
      partialize: (state) => ({ ids: state.ids }),
    }
  )
)
