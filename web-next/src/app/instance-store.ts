// @muw-owned

import { create } from 'zustand'

import { cascadeOffset } from './window-cascade'

/**
 * 应用实例。
 *
 * 「打开一个功能」= 创建一个实例；同一应用再次打开时复用既有实例（有就切、
 * 没有再开）。桌面 / 平板可同时显示多个实例，手机一次只显示一个、其余进
 * 「最近任务」，两者底层用的是同一份实例列表。
 */
export type AppInstance = {
  id: string
  /** 应用 id，对应清单的 `AppEntry.id` */
  appId: string
  title: string
  /** 实例内部地址（memory history 的当前路径） */
  path: string
  /** 打开时带入的参数 */
  params: Record<string, string>
  /** 窗口几何（桌面 / 平板生效） */
  x: number
  y: number
  w: number
  h: number
  zIndex: number
  minimized: boolean
  /** 是否处于最大化（还原时用 `prev` 里的几何） */
  maximized: boolean
  /** 最大化前的几何，供还原 */
  prev?: { x: number; y: number; w: number; h: number }
  /**
   * 是否已经挂载过内容。刷新恢复出来的实例先不挂载：N 个实例同时渲染页面
   * 会齐发请求，等用户唤起（激活 / 从最近任务点开）再挂。
   */
  mounted: boolean
  /** 正在关窗：窗口据此播退场动画，动画走完由 store 真正移除 */
  closing?: boolean
}

type AppInstancesStore = {
  instances: AppInstance[]
  activeId: string | null
  /** 打开应用：已有同应用实例则激活，否则新建 */
  openApp: (
    appId: string,
    options?: {
      path?: string
      title?: string
      params?: Record<string, string>
      /**
       * 已有实例时是否跟到 `path` 去（深链用）。
       *
       * 默认不跟：抽屉 / Dock 反复打开同一个应用时，用户可能正停在它内部的
       * 某一页，不能被入口地址拽回首页。
       */
      resetPath?: boolean
    }
  ) => string
  activate: (id: string) => void
  close: (id: string) => void
  /** 实例内部跳转后回填地址与标题 */
  syncPath: (id: string, path: string, title: string) => void
  move: (id: string, x: number, y: number) => void
  /** 缩放：改窗口的宽高（拖右下角把手时连续调用） */
  setGeometry: (
    id: string,
    geometry: Partial<Pick<AppInstance, 'x' | 'y' | 'w' | 'h'>>
  ) => void
  /** 最大化：记住当前几何再铺满可用区 */
  maximizeWindow: (
    id: string,
    bounds: { x: number; y: number; w: number; h: number }
  ) => void
  /** 还原到最大化前的几何 */
  restoreWindowSize: (id: string) => void
  minimize: (id: string) => void
  restore: (id: string) => void
  /** 刷新后恢复上次打开的实例（全部收起、不预挂载） */
  restoreFromSession: () => void
  closeAll: () => void
}

const STORAGE_KEY = 'app-instances'

/** 持久化只留重开需要的最小集：地址、标题、几何 */
type PersistedInstance = Pick<
  AppInstance,
  'appId' | 'title' | 'path' | 'params' | 'x' | 'y' | 'w' | 'h'
>

function loadPersisted(): PersistedInstance[] {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? (parsed as PersistedInstance[]) : []
  } catch {
    return []
  }
}

function persist(instances: AppInstance[]) {
  try {
    sessionStorage.setItem(
      STORAGE_KEY,
      JSON.stringify(
        instances.map(({ appId, title, path, params, x, y, w, h }) => ({
          appId,
          title,
          path,
          params,
          x,
          y,
          w,
          h,
        }))
      )
    )
  } catch {
    /* 私密模式等场景静默失败 */
  }
}

/** 关窗分两段：先标记 closing 让窗口播退场动画，到点再真正移除 */
const CLOSE_ANIMATION_MS = 180
const closeTimers = new Map<string, ReturnType<typeof setTimeout>>()

/** 取消一个还没落地的关闭（动画期间又把同一个应用叫起来时用） */
function cancelPendingClose(id: string) {
  const timer = closeTimers.get(id)
  if (timer !== undefined) {
    clearTimeout(timer)
    closeTimers.delete(id)
  }
}

let sequence = 0
function nextInstanceId(appId: string) {
  sequence += 1
  return `${appId}-${sequence}`
}

/**
 * 窗口 z 序分配：区间 [10, Z_CAP]，窗口层压在弹窗之下；超过上限时按原相对
 * 顺序紧凑重排，避免反复激活后无限爬升盖住浮层。
 */
const Z_BASE = 10
const Z_CAP = 45
let zCounter = Z_BASE

function nextZ(instances: AppInstance[]): number {
  if (zCounter < Z_CAP) return ++zCounter
  const sorted = [...instances].sort((a, b) => a.zIndex - b.zIndex)
  sorted.forEach((item, index) => {
    item.zIndex = Z_BASE + index
  })
  zCounter = Z_BASE + sorted.length
  return ++zCounter
}

/** 默认几何：约占七成屏、居中，多开时按视口算出的落位依次错开 */
function defaultGeometry(index: number) {
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1440
  const vh = typeof window !== 'undefined' ? window.innerHeight : 900
  const w = Math.round(Math.min(Math.max(vw * 0.72, 880), 1440))
  const h = Math.round(Math.min(Math.max(vh * 0.72, 520), 940))
  const { dx, dy } = cascadeOffset(index, vw, vh, w, h)
  const x = Math.min(Math.max((vw - w) / 2 + dx, 24), vw - w - 24)
  const y = Math.min(Math.max((vh - h) / 2 + dy, 16), vh - h - 16)
  return { x, y, w, h }
}

export const useAppInstancesStore = create<AppInstancesStore>((set, get) => ({
  instances: [],
  activeId: null,

  openApp: (appId, options) => {
    const existing = get().instances.find((item) => item.appId === appId)
    if (existing) {
      cancelPendingClose(existing.id)
      const deepLink =
        options?.resetPath && options.path && options.path !== existing.path
          ? options.path
          : undefined
      set((state) => ({
        activeId: existing.id,
        instances: state.instances.map((item) =>
          item.id === existing.id
            ? {
                ...item,
                // 地址变了 ⇒ 实例内的 memory router 会按新地址重建（见 AppHost）
                ...(deepLink ? { path: deepLink } : {}),
                minimized: false,
                mounted: true,
                closing: false,
                zIndex: nextZ(state.instances),
              }
            : item
        ),
      }))
      return existing.id
    }
    const id = nextInstanceId(appId)
    set((state) => {
      const geometry = defaultGeometry(state.instances.length)
      const instance: AppInstance = {
        id,
        appId,
        title: options?.title ?? appId,
        path: options?.path ?? '/',
        params: options?.params ?? {},
        ...geometry,
        zIndex: nextZ(state.instances),
        minimized: false,
        maximized: false,
        mounted: true,
      }
      return { instances: [...state.instances, instance], activeId: id }
    })
    return id
  },

  activate: (id) => {
    cancelPendingClose(id)
    set((state) => {
      if (!state.instances.some((item) => item.id === id)) return state
      return {
        activeId: id,
        instances: state.instances.map((item) =>
          item.id === id
            ? {
                ...item,
                minimized: false,
                mounted: true,
                closing: false,
                zIndex: nextZ(state.instances),
              }
            : item
        ),
      }
    })
  },

  close: (id) => {
    if (!get().instances.some((item) => item.id === id)) return
    if (closeTimers.has(id)) return
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id ? { ...item, closing: true } : item
      ),
    }))
    closeTimers.set(
      id,
      setTimeout(() => {
        closeTimers.delete(id)
        // 动画走完才真正移除（activeId 落到最后一个实例上，与原来一致）
        useAppInstancesStore.setState((state) => {
          const instances = state.instances.filter((item) => item.id !== id)
          const activeId =
            state.activeId === id
              ? (instances.at(-1)?.id ?? null)
              : state.activeId
          return { instances, activeId }
        })
      }, CLOSE_ANIMATION_MS)
    )
  },

  syncPath: (id, path, title) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id ? { ...item, path, title } : item
      ),
    }))
  },

  move: (id, x, y) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id ? { ...item, x, y } : item
      ),
    }))
  },

  setGeometry: (id, geometry) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id ? { ...item, ...geometry } : item
      ),
    }))
  },

  maximizeWindow: (id, bounds) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id
          ? {
              ...item,
              prev: item.maximized
                ? item.prev
                : { x: item.x, y: item.y, w: item.w, h: item.h },
              maximized: true,
              ...bounds,
            }
          : item
      ),
    }))
  },

  restoreWindowSize: (id) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id
          ? { ...item, ...(item.prev ?? {}), prev: undefined, maximized: false }
          : item
      ),
    }))
  },

  minimize: (id) => {
    set((state) => ({
      instances: state.instances.map((item) =>
        item.id === id ? { ...item, minimized: true } : item
      ),
      activeId: state.activeId === id ? null : state.activeId,
    }))
  },

  restore: (id) => get().activate(id),

  restoreFromSession: () => {
    const persisted = loadPersisted()
    if (persisted.length === 0) return
    set(() => {
      const instances = persisted.map<AppInstance>((item, index) => ({
        ...item,
        id: nextInstanceId(item.appId),
        zIndex: Z_BASE + index + 1,
        // 恢复出来的实例先不挂内容、先收进 Dock：否则刷新即 N 个页面齐发请求
        minimized: true,
        maximized: false,
        mounted: false,
      }))
      zCounter = Z_BASE + instances.length
      return { instances, activeId: null }
    })
  },

  closeAll: () => {
    for (const item of [...get().instances]) get().close(item.id)
  },
}))

// 实例列表变化即落盘（sessionStorage），刷新后据此恢复
useAppInstancesStore.subscribe((state) => persist(state.instances))
