// @muw-owned
import type { TFunction } from 'i18next'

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

// 作用域令牌的词表（resource:action）按资源聚合展示；资源名与权限目录同一批文案。
const API_RESOURCE_LABELS: Record<string, string> = {
  profile: 'Profile',
  api_key: 'API keys',
  usage: 'Usage',
  wallet: 'Wallet',
  account_security: 'Account security',
  user: 'Users',
  billing: 'Billing management',
  model: 'Models',
  deployment: 'Deployments',
  log: 'Logs',
  redemption: 'Redemption codes',
  group: 'Groups',
  option: 'System settings',
  plugin: 'Task plugins',
  ops: 'Operations',
  channel: 'Channel Management',
  audit: 'Audit Logs',
  task_plugin: 'Task Plugin',
}

const API_ACTION_LABELS: Record<string, string> = {
  read: 'View',
  write: 'Edit',
}

/** 单个 scope 的展示文案：标准 OIDC scope 用固定说明，resource:action 用「资源 · 动作」。 */
export function scopeLabel(scope: string, t: TFunction): string {
  const [resource, action] = scope.split(':', 2)
  if (action) {
    const resourceLabel = API_RESOURCE_LABELS[resource]
    if (resourceLabel) {
      const actionLabel = API_ACTION_LABELS[action] ?? action
      return `${t(resourceLabel)} · ${t(actionLabel)}`
    }
  }
  return t(SCOPE_LABELS[scope] ?? scope)
}

// isApiScope 报告 scope 是否属于本站作用域令牌（resource:action）。
export function isApiScope(scope: string): boolean {
  const parts = scope.split(':')
  return parts.length === 2 && parts[0] !== '' && parts[1] !== ''
}

// scope 列表 → 展示文案（未知 scope 原样输出）。
export function scopeTextList(scopes: string[], t: TFunction): string[] {
  return scopes.map((scope) => scopeLabel(scope, t))
}
