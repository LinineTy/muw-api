import type { TFunction } from 'i18next'

// Labels for the decision events recorded by the backend request policy state
// (reasons, sources and health), the session behaviors, and the auto-disable
// sources reported by the channel operations summary.
export function policyLabel(t: TFunction, value: string): string {
  switch (value) {
    case 'upstream_failure':
      return t('Upstream request failed')
    case 'request_failed':
      return t('Request failed')
    case 'task_failed':
      return t('Task failed')
    case 'strict_session':
      return t('Session behavior prevents switching channels')
    case 'attempt_budget_exhausted':
      return t('Total attempt budget exhausted')
    case 'channel_error':
      return t('Channel error')
    case 'unrecognized_status':
      return t('Unrecognized status code')
    case 'task_accepted':
      return t('The task was accepted; submission cannot be replayed')
    case 'pinned_channel':
      return t('Fixed channel constraint')
    case 'local_rejection':
      return t('Request rejected locally')
    case 'non_retryable_error':
    case 'system_retry_exclusion':
      return t('System retry exclusion')
    case 'status_not_retryable':
      return t('Status is outside the retry rules')
    case 'retry_status_matched':
      return t('Status matches the retry rules')
    case 'session_rule_matched':
      return t('Session rule matched')
    case 'channel_selected':
      return t('Channel selected')
    case 'channel_cooling_down':
      return t('Channel is cooling down after rate limits')
    case 'user_channel_block':
      return t('Channel is blocked for this user')
    case 'account_guard_skip':
      return t('Account skipped by a quota rule')
    case 'no_available_channel':
      return t('No available channel')
    case 'request_completed':
      return t('Request completed')
    case 'stream_not_successful':
      return t('Stream did not complete successfully')
    case 'channel':
      return t('Channel')
    case 'global':
      return t('Global default')
    case 'global_and_channel':
      return t('Global and channel settings')
    case 'session_rule':
      return t('Session rule')
    case 'system':
      return t('System constraint')
    case 'routing':
      return t('Channel selection')
    case 'upstream':
      return t('Upstream response')
    case 'transport':
      return t('Upstream connection')
    case 'local':
      return t('Local check')
    case 'channel_constraint':
      return t('Fixed channel constraint')
    case 'unchanged':
      return t('Unchanged')
    case 'channel_disable_requested':
      return t('Channel disable requested')
    case 'key_disable_requested':
      return t('Current key disable requested')
    case 'off':
    case '':
      return t('Do not keep sessions')
    case 'prefer':
      return t('Prefer the original channel, allow switching')
    case 'strict':
      return t('Require the original channel')
    default: {
      // 错误码：调用决策记录里记的是原始码（context_window_exceeded 这种），
      // 直接摆给管理员看等于没翻译。前端文案与后端 relay_error 词条同源，
      // 键名把分隔符换成下划线（避免 i18next 当成嵌套键）。
      const localized = relayErrorLabel(t, value)
      return localized
    }
  }
}

/**
 * 错误码 → 本地化文案；命中时保留原始码在括号里，排查时仍能对上上游日志。
 */
export function relayErrorLabel(t: TFunction, code: string): string {
  if (!code) return code
  const key = `relay_error_${code.toLowerCase().replace(/[:.-]/g, '_')}`
  const translated = t(key)
  // 带 Go 模板占位符的条目（{{.Model}} 这种）前端拿不到变量，回退原始码，别把花括号摆给管理员。
  if (!translated || translated === key || translated.includes('{{'))
    return code
  return `${translated} (${code})`
}
