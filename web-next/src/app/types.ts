// @muw-owned

import type { LucideIcon } from 'lucide-react'
import type { ComponentType, LazyExoticComponent } from 'react'

/**
 * 应用清单的类型定义。
 *
 * 这套壳用「应用（app）」取代「页面（route）」作为用户可见的单位：
 * 每个应用是一个可独立打开的组件，抽屉、搜索、A-Z、窗口标题与可见性
 * 全部由清单这一个来源推导，不再散在导航项 / URL 映射表 / 路由文件三处。
 */

/** 抽屉的两个视图：普通用户视图与管理视图（后者仅管理员可见） */
export type AppScope = 'user' | 'admin'

/** 分类：用于配置归属与后续归类，抽屉默认不按分类分栏 */
export type AppCategory = 'chat' | 'console' | 'personal' | 'admin' | 'addon'

export type AppModuleKey = {
  /** 对应后台侧栏模块配置的 section */
  section: string
  /** 对应 section 下的 module */
  module: string
}

export type AppVisibility = {
  /** 最低角色；不填表示登录即可见 */
  requiredRole?: number
  /** 后台模块开关位置；不填表示不参与开关控制 */
  module?: AppModuleKey
  /** `/api/status` 里的开关名；为 false 时该应用不出现（如公告、FAQ 这类后台可关的内容） */
  statusFlag?: string
}

/** 应用组件收到的 props */
export type AppViewProps = {
  /** 实例 id：同一应用多开时由它区分 */
  instanceId: string
  /** 打开时带入的参数（深链或调用方给出） */
  params: Readonly<Record<string, string>>
  /** 更新本实例的标题（窗口标题栏 / 最近任务用） */
  setTitle: (title: string) => void
}

export type AppComponent =
  | ComponentType<AppViewProps>
  | LazyExoticComponent<ComponentType<AppViewProps>>

export type AppEntry = {
  /** 稳定 id：深链 `?app=<id>`、实例身份、可见性配置都用它 */
  id: string
  /** 标题，i18n key（本项目约定 key 即英文原句） */
  title: string
  icon: LucideIcon
  category: AppCategory
  scope: AppScope
  visibility?: AppVisibility
  component: AppComponent
  /**
   * 实例内部的入口地址（打开应用时 memory history 的初始项）。
   *
   * 缺省表示这个应用不需要路由：宿主直接渲染它的组件。迁移过来的老页面靠
   * 路由兜底（它们还在用 useNavigate / useSearch / URL 状态），新写的应用
   * 应当是纯组件，不填这一项。
   */
  entryPath?: string
  /** 迁移期的旧路径：深链映射与回退用 */
  legacyPaths?: string[]
  /** A-Z 索引用的排序键；中文按拼音首字母，缺省取 title */
  sortKey?: string
}

/** 侧栏模块开关的默认表结构（与后台配置同构） */
export type SidebarModulesConfig = Record<
  string,
  { enabled: boolean } & Record<string, boolean>
>
