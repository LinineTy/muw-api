// @muw-owned
import type { TFunction } from 'i18next'

import type { PermissionResourceDef } from '@/lib/admin-permissions'

// 同意页与申请页共享的 scope 文案（key 即英文原文，翻译在 locales 里）。
export const SUPPORTED_SCOPES = [
  'openid',
  'profile',
  'email',
  'group',
  'offline_access',
] as const

export const SCOPE_LABELS: Record<string, string> = {
  openid: 'Confirm that you are signed in to this site',
  profile: 'Read your username, display name and avatar',
  email: 'Read your email address',
  group: 'Read your group and subscription tier',
  offline_access:
    'Keep access while the application refreshes it in the background',
}

// 词表里的 resource/action 文案（键即 i18n key）：由作用域词表提供，前端不维护副本。
export type ScopeCatalogLabels = {
  resources: Record<string, string>
  actions: Record<string, string>
}

/** 把作用域词表（未按角色裁剪）展开成 scope 资源/动作的查找表。 */
export function scopeCatalogLabels(
  resources?: PermissionResourceDef[]
): ScopeCatalogLabels {
  const resourceLabels: Record<string, string> = {}
  const actionLabels: Record<string, string> = {}
  for (const resource of resources ?? []) {
    resourceLabels[resource.resource] = resource.label_key
    for (const action of resource.actions ?? []) {
      actionLabels[action.action] = action.label_key
    }
  }
  return { resources: resourceLabels, actions: actionLabels }
}

// isApiScope 报告 scope 是否属于本站作用域令牌（resource:action）。
export function isApiScope(scope: string): boolean {
  const parts = scope.split(':')
  return parts.length === 2 && parts[0] !== '' && parts[1] !== ''
}

/** 单个 scope 的展示文案：标准 OIDC scope 用固定说明，resource:action 用「资源 · 动作」。 */
export function scopeLabel(
  scope: string,
  t: TFunction,
  labels?: ScopeCatalogLabels
): string {
  const [resource, action] = scope.split(':', 2)
  if (isApiScope(scope) && action && labels?.resources[resource]) {
    const actionLabel = labels.actions[action] ?? action
    return `${t(labels.resources[resource])} · ${t(actionLabel)}`
  }
  return t(SCOPE_LABELS[scope] ?? scope)
}

// scope 列表 → 展示文案（未知 scope 原样输出）。
export function scopeTextList(
  scopes: string[],
  t: TFunction,
  labels?: ScopeCatalogLabels
): string[] {
  return scopes.map((scope) => scopeLabel(scope, t, labels))
}
