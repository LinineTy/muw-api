// @muw-owned

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

/** 桌面小组件的位置（列 / 行），与图标一样属于本机桌面偏好 */
export type WidgetCell = { col: number; row: number }

type DesktopWidgetsStore = {
  /** 组件 id → 落格；没有记录的组件按注册表顺序自动排 */
  positions: Record<string, WidgetCell>
  setPosition: (id: string, cell: WidgetCell) => void
  reset: () => void
}

export const useDesktopWidgetsStore = create<DesktopWidgetsStore>()(
  persist(
    (set, get) => ({
      positions: {},
      setPosition: (id, cell) =>
        set({ positions: { ...get().positions, [id]: cell } }),
      reset: () => set({ positions: {} }),
    }),
    {
      name: 'app-desktop-widgets',
      partialize: (state) => ({ positions: state.positions }),
    }
  )
)
