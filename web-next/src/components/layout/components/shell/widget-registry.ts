// @muw-owned
import type { ComponentType } from 'react'

import { DesktopBalance } from './desktop-balance'
import { DesktopModelHealth } from './desktop-model-health'
import { DesktopNotices } from './desktop-notices'
import { DesktopRequests } from './desktop-requests'
import { DesktopSystemMetrics } from './desktop-system-metrics'
import type { WidgetSize } from './widget'

/**
 * OS 桌面 · 小组件注册表（**唯一来源**）
 *
 * 桌面网格的渲染顺序、「偏好设置」弹窗里的开关列表，都从这里取 —— 加/删组件只改这一处，
 * 不会出现"网格里有、菜单里没有"这种对不上的情况。
 *
 * 字段：
 * - id：显隐偏好的键（widget-store 的 hidden 映射），**改名等于重置用户偏好**，别乱动
 * - labelKey：菜单里的显示名，用现有 i18n 键（i18n 的键就是英文原句，凭空造键＝新增漏译）
 * - Render：组件本体（无 props，自己取数；无数据时自行 return null）
 *
 * 公告卡（announcements）也在列表里：它是一员桌面组件，显隐走自己的
 * `notice-store`（卡上的 × 用同一个状态），在「偏好设置」弹窗里一起勾选。
 */
export interface WidgetEntry {
  id: string
  labelKey: string
  /** 占几格（列 × 行）；桌面网格定位与拖拽吸附都按它算 */
  size: WidgetSize
  Render: ComponentType
}

/** 顺序 = 桌面网格里的摆放顺序（行优先） */
export const WIDGETS: WidgetEntry[] = [
  {
    id: 'system-load',
    labelKey: 'System Load',
    size: '2x1',
    Render: DesktopSystemMetrics,
  },
  {
    id: 'model-health',
    labelKey: 'Model Health',
    size: '1x1',
    Render: DesktopModelHealth,
  },
  { id: 'balance', labelKey: 'Balance', size: '2x1', Render: DesktopBalance },
  {
    id: 'requests',
    labelKey: 'Requests',
    size: '1x1',
    Render: DesktopRequests,
  },
  {
    id: 'announcements',
    labelKey: 'System Announcements',
    size: '3x2',
    Render: DesktopNotices,
  },
]
