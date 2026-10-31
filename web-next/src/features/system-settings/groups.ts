// @muw-owned

import type { TFunction } from 'i18next'
import {
  Box,
  CreditCard,
  Layout,
  Route,
  Settings,
  Shield,
  ShieldAlert,
  Wrench,
  type LucideIcon,
} from 'lucide-react'

import { getAuthSectionNavItems } from './auth/section-registry'
import { getBillingSectionNavItems } from './billing/section-registry'
import { getContentSectionNavItems } from './content/section-registry'
import { getModelsSectionNavItems } from './models/section-registry'
import { getOperationsSectionNavItems } from './operations/section-registry'
import { getPolicySectionNavItems } from './request-policies/section-registry'
import { getSecuritySectionNavItems } from './security/section-registry'
import { getSiteSectionNavItems } from './site/section-registry'

/**
 * 系统设置的分组目录 —— 设置窗口里唯一的导航来源。
 *
 * 一层分组、一层条目、一层编辑页：分组页与组内列表页都由这份表推导，新增一组
 * 只需要在这里加一行，不用再改侧栏配置。
 */
export type SettingsGroup = {
  /** 与路由段一致（`/system-settings/<id>`） */
  id: string
  /** 分组名（i18n key 即英文原句） */
  titleKey: string
  icon: LucideIcon
  /** 组内条目（`{ title, url }`），来自各组的 section registry */
  getNavItems: (t: TFunction) => { title: string; url: string }[]
}

export const SETTINGS_GROUPS: SettingsGroup[] = [
  {
    id: 'site',
    titleKey: 'Site & Branding',
    icon: Settings,
    getNavItems: getSiteSectionNavItems,
  },
  {
    id: 'auth',
    titleKey: 'Authentication',
    icon: Shield,
    getNavItems: getAuthSectionNavItems,
  },
  {
    id: 'billing',
    titleKey: 'Billing & Payment',
    icon: CreditCard,
    getNavItems: getBillingSectionNavItems,
  },
  {
    id: 'models',
    titleKey: 'Models',
    icon: Box,
    getNavItems: getModelsSectionNavItems,
  },
  {
    id: 'request-policies',
    titleKey: 'Request policies',
    icon: Route,
    getNavItems: getPolicySectionNavItems,
  },
  {
    id: 'security',
    titleKey: 'Security & Limits',
    icon: ShieldAlert,
    getNavItems: getSecuritySectionNavItems,
  },
  {
    id: 'content',
    titleKey: 'Console Content',
    icon: Layout,
    getNavItems: getContentSectionNavItems,
  },
  {
    id: 'operations',
    titleKey: 'Operations',
    icon: Wrench,
    getNavItems: getOperationsSectionNavItems,
  },
]

/** 分组的地址（列表页） */
export function settingsGroupPath(groupId: string): string {
  return `/system-settings/${groupId}`
}

/** 按 id 取分组 */
export function getSettingsGroup(groupId: string): SettingsGroup | undefined {
  return SETTINGS_GROUPS.find((group) => group.id === groupId)
}

/** 全部条目数（分组卡片页标题用） */
export function countSettingsSections(t: TFunction): number {
  return SETTINGS_GROUPS.reduce(
    (total, group) => total + group.getNavItems(t).length,
    0
  )
}
