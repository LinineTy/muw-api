// @muw-owned
import type { RateLimit } from './api'

/** 限速分三组：前四个维度共用一个桶（护上游），其余按用户各算各的 / 点名到人。 */
export type LimitGroup = 'shared' | 'user' | 'person'

export type ScopeMeta = {
  value: string
  /** i18n 源文案 */
  label: string
  /** 分组弹窗里用的短名（组已经把"共享/按用户"说清了） */
  short: string
  hint: string
  group: LimitGroup
}

export const SCOPES: ScopeMeta[] = [
  {
    value: 'model',
    label: 'Model (shared bucket)',
    short: 'Model',
    hint: 'All channels of this model share one bucket, to protect upstreams',
    group: 'shared',
  },
  {
    value: 'channel',
    label: 'Channel (shared bucket)',
    short: 'Channel',
    hint: 'Every model on that channel shares one bucket, to protect the upstream',
    group: 'shared',
  },
  {
    value: 'channel_model',
    label: 'Channel × model (shared bucket)',
    short: 'Channel × model',
    hint: 'That channel serving that model shares one bucket, to protect upstreams',
    group: 'shared',
  },
  {
    value: 'channel_model_group',
    label: 'Channel × model group (shared bucket)',
    short: 'Channel × model group',
    hint: 'That channel serving that model group shares one bucket',
    group: 'shared',
  },
  {
    value: 'account',
    label: 'Account (shared bucket)',
    short: 'Account',
    hint: 'Every channel bound to that account shares one bucket, matching upstream per-account limits',
    group: 'shared',
  },
  {
    value: 'account_model',
    label: 'Account × model (shared bucket)',
    short: 'Account × model',
    hint: 'That account serving that model shares one bucket',
    group: 'shared',
  },
  {
    value: 'model_group',
    label: 'Model group',
    short: 'Model group',
    hint: 'Each user assigned to this model group gets their own bucket',
    group: 'user',
  },
  {
    value: 'user_group',
    label: 'User group',
    short: 'User group',
    hint: 'Each user in this user group gets their own bucket',
    group: 'user',
  },
  {
    value: 'user',
    label: 'User (total)',
    short: 'User',
    hint: 'That user overall, regardless of channel',
    group: 'user',
  },
  {
    value: 'user_model_group',
    label: 'User × model group',
    short: 'User × model group',
    hint: 'That user inside that model group',
    group: 'person',
  },
  {
    value: 'user_model',
    label: 'User × model',
    short: 'User × model',
    hint: 'That user on that model, regardless of channel',
    group: 'person',
  },
  {
    value: 'user_channel',
    label: 'User × channel',
    short: 'User × channel',
    hint: 'That user on that channel, regardless of model',
    group: 'person',
  },
  {
    value: 'user_channel_model',
    label: 'User × channel × model',
    short: 'User × channel × model',
    hint: 'Adds a stricter limit for that user on that channel for that model',
    group: 'person',
  },
]

export const GROUPS: { key: LimitGroup; label: string; note: string }[] = [
  { key: 'shared', label: 'Shared', note: 'All requests combined' },
  { key: 'user', label: 'Per user', note: 'Counted per user' },
  { key: 'person', label: 'Named users', note: 'Named users only' },
]

const BY_VALUE = new Map(SCOPES.map((scope) => [scope.value, scope]))

export const scopeMeta = (scope: string) => BY_VALUE.get(scope)
export const scopeLabel = (scope: string) => BY_VALUE.get(scope)?.label ?? scope
export const scopeShort = (scope: string) => BY_VALUE.get(scope)?.short ?? scope
export const scopeHint = (scope: string) => BY_VALUE.get(scope)?.hint ?? ''
export const groupOf = (scope: string): LimitGroup =>
  BY_VALUE.get(scope)?.group ?? 'user'
export const groupMeta = (key: LimitGroup) =>
  GROUPS.find((group) => group.key === key) ?? GROUPS[1]

export type Translate = (
  key: string,
  options?: Record<string, unknown>
) => string

/** 空档：配了但三个数值都是 0，等于什么都不限。 */
export function isBlankLimit(row: RateLimit): boolean {
  const windowed =
    row.window_seconds > 0 && (row.window_total > 0 || row.window_success > 0)
  return row.rpm === 0 && row.qps === 0 && row.concurrency === 0 && !windowed
}

export type LimitState = 'active' | 'inactive' | 'blank'

export function stateOf(row: RateLimit): LimitState {
  if (isBlankLimit(row)) return 'blank'
  return row.enabled ? 'active' : 'inactive'
}

export function stateLabelKey(state: LimitState): string {
  if (state === 'blank') return 'Not configured'
  return state === 'active' ? 'Active' : 'Inactive'
}

const userOf = (row: RateLimit, t: Translate) =>
  row.user_id > 0
    ? `#${row.user_id}${row.user_name ? ` ${row.user_name}` : ''}`
    : t('All users')

const channelOf = (row: RateLimit) =>
  `#${row.channel_id}${row.channel_name ? ` ${row.channel_name}` : ''}`

const accountOf = (row: RateLimit) =>
  `#${row.account_id}${row.account_name ? ` ${row.account_name}` : ''}`

/** 限制对象：谁 → 渠道 → 模型组 → 模型，用 × 连（后端保存时会把无关字段清零）。 */
export function targetOf(
  row: RateLimit,
  t: Translate,
  groupName: (id: number) => string
): string {
  const user = userOf(row, t)
  const channel = channelOf(row)
  const account = accountOf(row)
  const group = `${t('Model group')} ${groupName(row.model_group_id)}`
  switch (row.scope) {
    case 'model':
      return row.model_name
    case 'channel':
      return channel
    case 'channel_model':
      return [channel, row.model_name].join(' × ')
    case 'channel_model_group':
      return [channel, group].join(' × ')
    case 'account':
      return account
    case 'account_model':
      return [account, row.model_name].join(' × ')
    case 'model_group':
      return group
    case 'user_group':
      return row.group_name
    case 'user_model_group':
      return [user, group].join(' × ')
    case 'user_model':
      return [user, row.model_name].join(' × ')
    case 'user_channel':
      return [user, channel].join(' × ')
    case 'user_channel_model':
      return [user, channel, row.model_name].join(' × ')
    default:
      return user
  }
}

/** 限制值：主行 RPM · QPS · 并发；窗口档另起一行。 */
export function limitText(
  row: RateLimit,
  t: Translate
): { main: string; window: string } {
  if (isBlankLimit(row)) return { main: '-', window: '' }
  const main = [
    row.rpm > 0 ? `${row.rpm} RPM` : '',
    row.qps > 0 ? `${row.qps} QPS` : '',
    row.concurrency > 0 ? `${row.concurrency} ${t('concurrent')}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
  const parts: string[] = []
  if (row.window_total > 0) {
    parts.push(t('{{count}} requests', { count: row.window_total }))
  }
  if (row.window_success > 0) {
    parts.push(t('{{count}} successful', { count: row.window_success }))
  }
  const window =
    row.window_seconds > 0 && parts.length > 0
      ? `${t('Every {{seconds}}s', { seconds: row.window_seconds })}: ${parts.join(' · ')}`
      : ''
  return { main: main || '-', window }
}

/** 一组内的限速区间（只算生效的），没生效的返回 null。 */
export function rangeText(rows: RateLimit[], t: Translate): string | null {
  const live = rows.filter((row) => row.enabled && !isBlankLimit(row))
  if (live.length === 0) return null
  const rpm = live.map((row) => row.rpm).filter((value) => value > 0)
  const qps = live.map((row) => row.qps).filter((value) => value > 0)
  const concurrency = live
    .map((row) => row.concurrency)
    .filter((value) => value > 0)
  const parts: string[] = []
  if (rpm.length > 0)
    parts.push(`${Math.min(...rpm)} ~ ${Math.max(...rpm)} RPM`)
  if (qps.length > 0)
    parts.push(`${Math.min(...qps)} ~ ${Math.max(...qps)} QPS`)
  if (concurrency.length > 0) {
    parts.push(
      `${Math.min(...concurrency)} ~ ${Math.max(...concurrency)} ${t('concurrent')}`
    )
  }
  return parts.length > 0 ? `${t('Rate limits')} ${parts.join(' · ')}` : null
}

/** 只保留生效（enabled 且非空档）的条目。 */
export const liveLimits = (rows: RateLimit[]) =>
  rows.filter((row) => row.enabled && !isBlankLimit(row))

/** 限速查询里的模型候选：选了渠道就只列该渠道的模型；渠道清单为空或缺省时
 * 退回全站清单，免得下拉直接变成空的。 */
export function modelOptionsForChannel(
  models: string[],
  channels: { id: number; models?: string[] }[],
  channelId: number
): string[] {
  if (channelId <= 0) return models
  const picked = channels.find((channel) => channel.id === channelId)
  if (!picked || !picked.models || picked.models.length === 0) return models
  return [...new Set(picked.models)].sort((a, b) => a.localeCompare(b))
}

/** 命中条件：除被查对象之外还需要满足的条件（用于"按对象查"）。 */
export function conditionOf(
  row: RateLimit,
  objectType: 'user_group' | 'user' | 'channel' | 'model',
  t: Translate,
  groupName: (id: number) => string
): string {
  const parts: string[] = []
  if (row.channel_id > 0 && objectType !== 'channel') parts.push(channelOf(row))
  if (row.model_name && objectType !== 'model') parts.push(row.model_name)
  if (
    row.model_group_id > 0 &&
    objectType !== 'user_group' &&
    objectType !== 'user'
  ) {
    parts.push(`${t('Model group')} ${groupName(row.model_group_id)}`)
  }
  return parts.length > 0 ? `${t('Only')} ${parts.join(' · ')}` : ''
}
