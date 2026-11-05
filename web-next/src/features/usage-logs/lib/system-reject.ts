// @muw-owned
import type { LogOtherData } from '../types'

/**
 * 「系统拦截」的细分：请求被本站闸门或系统侧校验拒掉，根本没到上游。
 * 日志列表只给这类行加标记，避免它们和上游返回的普通错误混在一起看不出区别。
 */
export type SystemRejectKind =
  | 'rate_limit'
  | 'model_unavailable'
  | 'no_channel'
  | 'context_window'
  | 'insufficient_quota'
  | 'blocked'

/** 细分 → i18n key（悬停提示用）。 */
export const SYSTEM_REJECT_LABEL_KEY: Record<SystemRejectKind, string> = {
  rate_limit: 'Rate limited by the gateway',
  model_unavailable: 'Model auto-disabled',
  no_channel: 'No available channel or account',
  context_window: 'Context window exceeded',
  insufficient_quota: 'Insufficient balance or quota',
  blocked: 'Blocked before reaching upstream',
}

/**
 * 判断一条日志是不是「系统拦截」，并给出细分。
 * 依据是写入侧打在 other 上的标记，不解析错误文本 —— 文本会被换语言、截断。
 */
export function getSystemRejectKind(
  other: LogOtherData | null | undefined
): SystemRejectKind | null {
  if (!other) return null
  if (other.context_window_exceeded === true) return 'context_window'
  if (other.pre_consume_failed === true) return 'insufficient_quota'
  if (other.system_reject === true) {
    switch (other.error_code) {
      case 'rate_limit_exceeded':
        return 'rate_limit'
      case 'model_unavailable':
        return 'model_unavailable'
      case 'get_channel_failed':
        return 'no_channel'
      default:
        return 'blocked'
    }
  }
  if (other.no_channel_selected === true) return 'no_channel'
  return null
}
