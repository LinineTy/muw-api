/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { StatusBadgeProps } from '@/components/status-badge'
import {
  BILLING_PRICING_VARS,
  normalizeTierLabel,
  parseTiersFromExpr,
  splitBillingExprAndRequestRules,
  type ParsedTier,
} from '@/features/pricing/lib/billing-expr'
import { NOTIFY_CHANNEL_LABEL_KEYS } from '@/lib/notify-channels'

import type { UsageLog } from '../data/schema'
import type { LogOtherData } from '../types'
import type { BackendAuditAction } from './audit-templates.generated'
import { OPTION_KEY_LABELS } from './option-key-labels'
import { buildQuotaAuditOperation } from './quota-audit-operation'

export { normalizeTierLabel }

const PARAM_OVERRIDE_ACTION_MAP: Record<string, string> = {
  set: 'Set',
  delete: 'Delete',
  copy: 'Copy',
  move: 'Move',
  append: 'Append',
  prepend: 'Prepend',
  trim_prefix: 'Trim Prefix',
  trim_suffix: 'Trim Suffix',
  ensure_prefix: 'Ensure Prefix',
  ensure_suffix: 'Ensure Suffix',
  trim_space: 'Trim Space',
  to_lower: 'To Lower',
  to_upper: 'To Upper',
  replace: 'Replace',
  regex_replace: 'Regex Replace',
  set_header: 'Set Header',
  delete_header: 'Delete Header',
  copy_header: 'Copy Header',
  move_header: 'Move Header',
  pass_headers: 'Pass Headers',
  sync_fields: 'Sync Fields',
  return_error: 'Return Error',
}

/**
 * Get localized label for a param override action
 */
export function getParamOverrideActionLabel(
  action: string,
  t: (key: string) => string
): string {
  const key = PARAM_OVERRIDE_ACTION_MAP[action.toLowerCase()]
  return key ? t(key) : action
}

/**
 * Parse a param override audit line into action and content
 */
export function parseAuditLine(
  line: string
): { action: string; content: string } | null {
  if (typeof line !== 'string') return null
  const firstSpace = line.indexOf(' ')
  if (firstSpace <= 0) return { action: line, content: line }
  return {
    action: line.slice(0, firstSpace),
    content: line.slice(firstSpace + 1),
  }
}

/**
 * Check if the log is a violation fee log
 */
export function isViolationFeeLog(other: LogOtherData | null): boolean {
  if (!other) return false
  return (
    other.violation_fee === true ||
    Boolean(other.violation_fee_code) ||
    Boolean(other.violation_fee_marker)
  )
}

function isPositiveFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0
}

function hasLegacySearchSurcharge(
  enabled: boolean | undefined,
  count: number | undefined,
  price: number | undefined
): boolean {
  return (
    enabled === true &&
    isPositiveFiniteNumber(count) &&
    isPositiveFiniteNumber(price)
  )
}

/**
 * Check whether a consume log includes an actual tool-call surcharge.
 * Structured surcharge items cover current logs, while the legacy fields keep
 * historical Web Search, File Search, and Image Generation logs visible.
 */
export function hasToolSurcharge(other: LogOtherData | null): boolean {
  if (!other) return false

  const hasStructuredSurcharge =
    Array.isArray(other.tool_surcharges) &&
    other.tool_surcharges.some(
      (item) =>
        typeof item?.name === 'string' &&
        item.name.trim() !== '' &&
        isPositiveFiniteNumber(item.count) &&
        isPositiveFiniteNumber(item.price)
    )
  if (hasStructuredSurcharge) return true

  if (
    hasLegacySearchSurcharge(
      other.web_search,
      other.web_search_call_count,
      other.web_search_price
    )
  ) {
    return true
  }

  if (
    hasLegacySearchSurcharge(
      other.file_search,
      other.file_search_call_count,
      other.file_search_price
    )
  ) {
    return true
  }

  return (
    other.image_generation_call === true &&
    isPositiveFiniteNumber(other.image_generation_call_price)
  )
}

/**
 * Parse the 'other' field from JSON string to object
 */
export function parseLogOther(other: string): LogOtherData | null {
  if (!other) return null
  try {
    return JSON.parse(other) as LogOtherData
  } catch (error) {
    // eslint-disable-next-line no-console
    console.error('Failed to parse log other field:', error)
    return null
  }
}

export function getReasoningEffortVariant(
  effort: string | undefined
): StatusBadgeProps['variant'] {
  switch (effort?.trim().toLowerCase()) {
    case 'max':
    case 'xhigh':
    case 'high':
      return 'orange'
    case 'medium':
      return 'yellow'
    case 'low':
    case 'minimal':
      return 'green'
    case 'none':
    default:
      return 'grey'
  }
}

/**
 * Get time color based on duration (in seconds)
 */
export function getTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 10) return 'success'
  if (seconds < 30) return 'warning'
  return 'danger'
}

/**
 * Get first-response-token color based on latency (in seconds)
 */
export function getFirstResponseTimeColor(
  seconds: number
): 'success' | 'warning' | 'danger' {
  if (seconds < 5) return 'success'
  if (seconds < 10) return 'warning'
  return 'danger'
}

/**
 * Get throughput color based on generated tokens per second
 */
export function getThroughputColor(
  tokensPerSecond: number
): 'success' | 'warning' | 'danger' {
  if (tokensPerSecond >= 30) return 'success'
  if (tokensPerSecond >= 15) return 'warning'
  return 'danger'
}

/**
 * Get response color using throughput only when enough output tokens exist.
 */
export function getResponseTimeColor(
  seconds: number,
  completionTokens: number
): 'success' | 'warning' | 'danger' {
  if (completionTokens < 100 || seconds <= 0) return getTimeColor(seconds)
  return getThroughputColor(completionTokens / seconds)
}

/**
 * Format model name with mapping indicator
 */
export function formatModelName(log: UsageLog): {
  name: string
  isMapped: boolean
  actualModel?: string
  responseModel?: LogOtherData['response_model']
} {
  const other = parseLogOther(log.other)
  const isMapped = !!(
    other?.is_model_mapped &&
    other?.upstream_model_name &&
    other.upstream_model_name !== ''
  )

  return {
    name: log.model_name,
    isMapped,
    actualModel: isMapped ? other.upstream_model_name : undefined,
    responseModel: other?.response_model,
  }
}

/**
 * Decode a base64-encoded billing expression. Safely returns an empty string
 * when the input is missing or malformed (e.g. legacy logs without expr_b64).
 */
export function decodeBillingExprB64(exprB64: string | undefined): string {
  if (!exprB64) return ''
  try {
    const binaryString =
      typeof window !== 'undefined'
        ? window.atob(exprB64)
        : Buffer.from(exprB64, 'base64').toString('binary')
    const bytes = new Uint8Array(binaryString.length)

    for (let i = 0; i < binaryString.length; i++) {
      bytes[i] = binaryString.charCodeAt(i)
    }

    if (typeof TextDecoder !== 'undefined') {
      return new TextDecoder().decode(bytes)
    }

    return decodeURIComponent(
      Array.prototype.map
        .call(bytes, (byte: number) => `%${byte.toString(16).padStart(2, '0')}`)
        .join('')
    )
  } catch {
    return ''
  }
}

/**
 * Resolve which parsed tier corresponds to the matched_tier label in a log
 * entry. Missing or unknown labels do not fall back to another tier because
 * that would display guessed unit prices.
 */
export function resolveMatchedTier(
  tiers: ParsedTier[],
  matchedLabel: string | undefined
): ParsedTier | null {
  if (tiers.length === 0) return null
  if (!matchedLabel) return null
  const found = tiers.find((tier) => {
    const l1 = normalizeTierLabel(tier.label)
    const l2 = normalizeTierLabel(matchedLabel)
    return l1 === l2 && l1 !== ''
  })
  return found || null
}

/**
 * Tiered pricing summary derived from an `other` log payload using the
 * billing-expression library. Returns null when the entry is not a tiered
 * billing log or the expression failed to parse.
 */
export interface TieredBillingSummary {
  tiers: ParsedTier[]
  tier: ParsedTier
  priceEntries: Array<{
    field: string
    shortLabel: string
    price: number
    unit?: 'request' | 'image'
  }>
}

/**
 * Whether the request payload reports any cache-related token usage. Used to
 * suppress cache pricing rows from the tiered breakdown when the request did
 * not exercise the cache path.
 */
export function hasAnyCacheTokens(
  other: LogOtherData | null | undefined
): boolean {
  if (!other) return false
  return (
    (other.cache_tokens || 0) > 0 ||
    (other.image_cache_tokens || 0) > 0 ||
    (other.cache_creation_tokens || 0) > 0 ||
    (other.cache_creation_tokens_5m || 0) > 0 ||
    (other.cache_creation_tokens_1h || 0) > 0 ||
    (other.cache_creation_tokens_12h || 0) > 0
  )
}

export function getTieredBillingSummary(
  other: LogOtherData | null
): TieredBillingSummary | null {
  if (!other || other.billing_mode !== 'tiered_expr') return null
  const exprStr = decodeBillingExprB64(other.expr_b64)
  if (!exprStr) return null
  const tiers = parseTiersFromExpr(
    splitBillingExprAndRequestRules(exprStr).billingExpr
  )
  const tier = resolveMatchedTier(tiers, other.matched_tier)
  if (
    other.billing_unit === 'request' &&
    typeof other.fixed_price === 'number' &&
    Number.isFinite(other.fixed_price) &&
    other.fixed_price >= 0
  ) {
    const fixedPrice = other.fixed_price
    const actualTier = tiers.find(
      (entry) =>
        normalizeTierLabel(entry.label) ===
          normalizeTierLabel(other.matched_tier) &&
        entry.billingUnit === 'request' &&
        entry.fixedPrice === fixedPrice
    ) ?? {
      label: other.matched_tier || '',
      conditions: [],
      billingUnit: 'request' as const,
      isFallback: false,
      fixedPrice,
    }
    return {
      tiers,
      tier: actualTier,
      priceEntries: [
        {
          field: 'fixedPrice',
          shortLabel:
            other.image_count !== undefined ? 'Per image' : 'Per-call',
          price: fixedPrice,
          unit: other.image_count !== undefined ? 'image' : 'request',
        },
      ],
    }
  }
  if (!tier) return null
  if (tier.billingUnit === 'request' && typeof tier.fixedPrice === 'number') {
    return {
      tiers,
      tier,
      priceEntries: [
        {
          field: 'fixedPrice',
          shortLabel: tier.imageCount ? 'Per image' : 'Per-call',
          price: tier.fixedPrice,
          unit: tier.imageCount ? 'image' : 'request',
        },
      ],
    }
  }

  const cacheTokensPresent = hasAnyCacheTokens(other)

  const priceEntries: TieredBillingSummary['priceEntries'] = []
  for (const v of BILLING_PRICING_VARS) {
    if (!v.field) continue
    if (v.group === 'cache' && !cacheTokensPresent) continue
    const raw = tier[v.field as keyof ParsedTier]
    const price = Number(raw)
    if (Number.isFinite(price) && price >= 0) {
      priceEntries.push({
        field: v.field,
        shortLabel: v.shortLabel,
        price,
      })
    }
  }
  return { tiers, tier, priceEntries }
}

/**
 * Calculate duration and return formatted result with color variant
 * @param submitTime - Submit timestamp
 * @param finishTime - Finish timestamp
 * @param unit - Unit of the timestamps ('seconds' or 'milliseconds')
 */
export function formatDuration(
  submitTime?: number,
  finishTime?: number,
  unit: 'seconds' | 'milliseconds' = 'milliseconds'
): { durationSec: number; variant: StatusBadgeProps['variant'] } | null {
  if (!submitTime || !finishTime) return null

  const durationSec =
    unit === 'milliseconds'
      ? (finishTime - submitTime) / 1000
      : finishTime - submitTime

  return { durationSec, variant: durationSec > 60 ? 'red' : 'green' }
}

/**
 * Maps a language-independent audit/login operation `action` to an i18n
 * template string (the template itself is the i18n key, with {{placeholders}}).
 *
 * The backend stores only `action` + structured `params` in `other.op`; the UI
 * renders localized content at display time so audit/login logs are fully
 * translatable instead of being frozen to whatever language was written to DB.
 */
/** 只在前端出现的动作：登录、令牌、清理这类不走审计兜底表。 */
type FrontendOnlyAuditAction =
  | 'generic'
  | 'log.clear'
  | 'login'
  | 'login.session_evicted'
  | 'token.create'
  | 'token.update'
  | 'token.status_update'
  | 'token.delete'
  | 'token.delete_batch'
  | 'token.key_view'
  | 'token.key_view_batch'

// 键必须与后端声明逐一对应：后端新增动作而这里没补文案时，TS 直接报错
// （后端声明见 common/audit_content.go，生成物由 `go run ./tools/auditgen` 更新）。
const AUDIT_TEMPLATE_TABLE: Record<
  BackendAuditAction | FrontendOnlyAuditAction,
  string
> = {
  // 账户 / 模型元数据 / 厂商 / 代理 / 任务 / 模型组 / 插件 / OIDC
  'proxy.test': 'Tested proxy {{id}}',
  'proxy.update': 'Updated proxy {{id}}',
  'proxy.backfill': 'Backfilled proxies from account settings',
  'system_task.clear_history': 'Cleared system task history',
  'model_group.rate_limit_save': 'Saved a request rate limit rule',
  'model_group.rate_limit_delete':
    'Deleted request rate limit rule (ID: {{id}})',
  'model_group.save': 'Saved a model group',
  'model_group.delete': 'Deleted model group (ID: {{id}})',
  'model_group.user_group_assign':
    'Updated model groups assigned to user groups',
  'option.model_pricing_preview': 'Previewed model pricing changes',
  'option.notifications_test': 'Sent a test notification',
  'option.notification_deliver':
    'Sent a custom notice to {{count}} of {{requested}} user(s) via {{channels}}: {{title}} (skipped {{skipped}})',
  'account.coding_plan_reset': 'Reset the coding plan usage of account {{id}}',
  'subscription.reset_window': 'Reset the usage window of subscription {{id}}',
  'channel.priority_reorder': 'Reordered the channel priority',
  'file.upload': 'Uploaded a file',
  'file.delete': 'Deleted file {{id}}',
  'option.request_policy': 'Updated request routing policy',
  'group_pin.product_save': 'Saved a pinned-group product',
  'group_pin.release': "Released a user's pinned group",
  'plugin.task_save': 'Uploaded a task plugin',
  'plugin.task_activate': 'Activated task plugin {{key}}',
  'plugin.task_version_delete':
    'Deleted version {{version}} of task plugin {{key}}',
  'ip_geo.update': 'Updated the IP geolocation database',
  'account.multi_key_manage': 'Managed account keys in multi-key mode',
  'oidc.application_review': 'Reviewed OIDC application (ID: {{id}})',
  'account.create': 'Created account {{name}} (type {{type}}, ID: {{id}})',
  'account.update': 'Updated account {{name}} (ID: {{id}})',
  'account.delete': 'Deleted account {{name}} (ID: {{id}})',
  'account.key_view': 'Viewed the key of account {{name}} (ID: {{id}})',
  'model.delete_batch': 'Batch deleted {{count}} models',
  'model.metadata.sync':
    'Synced model metadata ({{created}} created, {{updated}} updated)',
  'model.pricing.update': 'Updated pricing for {{count}} models',
  'vendor.metadata.save': 'Saved vendor {{name}}',
  'vendor.metadata.delete': 'Deleted vendor (ID: {{vendor_id}})',
  'vendor.assign':
    'Assigned models to vendor (target ID: {{target_vendor_id}})',
  'vendor.merge': 'Merged vendors into vendor {{target_vendor_id}}',
  'access_token.rename': 'Renamed access token “{{name}}”',
  'access_token.update': 'Updated access token “{{name}}”',
  'subscription.order_complete':
    'Completed subscription order (trade no: {{trade_no}})',
  'subscription.order_reject':
    'Rejected subscription order (trade no: {{trade_no}})',
  'redemption.delete_batch': 'Batch deleted {{count}} redemption codes',
  'model_group.assignment_save':
    'Saved channel picks for a model in a model group',
  'model_group.assignment_toggle':
    'Toggled a channel pick for a model in a model group',
  'model_group.models_save': 'Saved the mounted models of a model group',
  'model_group.model_toggle': 'Toggled a mounted model in a model group',
  'proxy.create': 'Created a proxy',
  'proxy.delete': 'Deleted proxy ({{id}})',
  'group_pin.product_delete': 'Deleted pinned-group product ({{id}})',
  'option.model_pricing_convert': 'Previewed the model pricing conversion',
  'plugin.task_update': 'Updated a task plugin',
  'plugin.task_status': 'Updated the status of task plugin {{key}}',
  'plugin.task_dryrun': 'Dry-ran task plugin {{key}}',
  'plugin.task_sources_update': 'Updated the task plugin marketplace sources',
  'probe_guard.flag_update': 'Updated probe guard flag ({{id}})',
  'vendor.operation_preview': 'Previewed a vendor operation',
  'token.create': 'API token creation',
  'token.update': 'API token configuration update',
  'token.status_update': 'API token status update',
  'token.delete': 'API token deletion',
  'token.delete_batch': 'API token batch deletion',
  'token.key_view': 'API token key access',
  'token.key_view_batch': 'API token batch key access',
  'access_token.generate': 'Generated a system access token',
  'access_token.revoke': 'Revoked the system access token',
  'user.2fa_setup': 'Started two-factor authentication setup',
  'user.2fa_enable': 'Enabled two-factor authentication',
  'user.2fa_disable_self': 'Disabled two-factor authentication',
  'user.2fa_backup_codes': 'Regenerated two-factor backup codes',
  'user.security_verify': 'Completed security verification',
  'user.password_change': 'Account password change',
  'user.binding_start': 'Account binding request',
  'user.binding_bind': 'Account binding',
  'user.binding_unbind': 'Account unlinking',
  'user.email_binding_resend': 'Email confirmation code resend',

  login: 'Logged in successfully via {{method}}',
  'login.session_evicted':
    'Evicted {{count}} stale session(s) to make room for a new login',
  // User management
  'user.create': 'Created user {{username}} (role {{role}})',
  'user.update': 'Updated user {{username}} (ID: {{id}})',
  'user.delete': 'Deleted user {{username}} (ID: {{id}})',
  'user.account_delete': 'Account deletion',
  'user.manage': 'Performed {{action}} on user {{username}} (ID: {{id}})',
  'user.quota_add': 'Increased user quota by {{quota}}',
  'user.quota_subtract': 'Decreased user quota by {{quota}}',
  'user.quota_override': 'Overrode user quota from {{from}} to {{to}}',
  'user.binding_clear': 'Cleared {{bindingType}} binding for user {{username}}',
  'user.2fa_disable': 'Force-disabled two-factor authentication for the user',
  'user.passkey_register': 'Registered a passkey',
  'user.passkey_delete': 'Deleted a passkey',
  'user.topup_complete': 'Completed top-up order for the user',
  'user.reset_passkey': 'Reset the user passkey',
  'user.oauth_unbind': 'Removed an OAuth binding for the user',
  'user.channel_block':
    'Removed channel {{channel_id}} from routing for user #{{id}}',
  'user.channel_block_batch':
    'Removed {{added}} of {{count}} channels from routing for user #{{id}}: {{channel_ids}}',
  'user.channel_unblock':
    'Restored channel {{channel_id}} to routing for user #{{id}}',
  // System settings
  'option.update': 'Updated system setting {{key}}',
  'option.update_bulk': 'Updated system settings {{keys}}',
  'option.passkey_domains':
    'Updated Passkey domains: removed {{domains}}; affected {{known}}; unknown {{unknown}}',
  'option.passkey_domains_confirmed':
    'Confirmed removal of Passkey domains: {{domains}}; affected {{known}}; unknown {{unknown}}',
  'option.passkey_domains_blocked':
    'Passkey domain change blocked: {{domains}}; affected {{known}}; unknown {{unknown}}',
  'option.passkey_domains_failed': 'Passkey domain update failed',
  'option.reset_ratio': 'Reset model ratios',
  'option.clear_affinity_cache': 'Cleared channel affinity cache',
  // Risk control
  'risk_control.adjust': 'Adjusted credit score by {{points}} points',
  'risk_control.revert_keyword_deduction':
    'Reverted a sensitive-word deduction of {{points}} points (log #{{log_id}}) for user {{target_user_id}}',
  'risk_control.revert_keyword_deductions':
    'Batch reverted {{count}} sensitive-word deductions ({{users}} users, {{points}} points restored)',
  'risk_control.revert_keyword_hits':
    'Reverted all deductions hitting keyword {{keyword}} ({{count}} logs, {{points}} points restored)',
  'risk_control.markers_update': 'Updated violation markers',
  'risk_control.markers_reset': 'Reset violation markers to defaults',
  'risk_control.analyze_markers': 'Ran marker analysis on recent error logs',
  'risk_control.regenerate_analysis_token':
    'Regenerated the internal marker analysis token',
  'risk_control.fetch_upstream_models':
    'Fetched upstream models for marker analysis',
  'risk_control.marker_accept': 'Accepted marker suggestion {{id}}',
  'risk_control.marker_reject': 'Rejected marker suggestion {{id}}',
  'risk_control.pledge':
    'Completed the content-safety pledge (+{{points}} points)',
  'risk_control.marker_analysis_prompt_reset':
    'Restored the marker analysis prompt to default',
  'risk_control.reset_credit_scores':
    'Reset all user credit scores to the full score ({{full_score}})',
  'operation.vision_fallback_prompt_reset':
    'Restored the vision fallback description prompt to default',
  // Custom OAuth
  'custom_oauth.create': 'Created a custom OAuth provider',
  'custom_oauth.update': 'Updated a custom OAuth provider',
  'custom_oauth.delete': 'Deleted a custom OAuth provider',
  // Performance / cache
  'performance.clear_disk_cache': 'Cleared disk cache',
  'performance.gc': 'Triggered garbage collection',
  'performance.clear_logs': 'Cleared log files',
  // Channel
  'channel.create': 'Created channel {{name}} (type {{type}}, count {{count}})',
  'channel.update': 'Updated channel {{name}} (ID: {{id}})',
  'channel.status_update': 'Updated channel status (ID: {{id}})',
  'channel.status_update_batch':
    'Batch updated channel status ({{count}}/{{total}} changed)',
  'channel.delete': 'Deleted channel {{name}} (ID: {{id}})',
  'channel.delete_batch': 'Batch deleted {{count}} channels',
  'channel.delete_disabled': 'Deleted all disabled channels ({{count}})',
  'channel.key_view': 'Viewed channel key {{name}} (ID: {{id}})',
  'channel.tag_disable': 'Disabled channels with tag {{tag}}',
  'channel.tag_enable': 'Enabled channels with tag {{tag}}',
  'channel.tag_edit': 'Edited channels with tag {{tag}}',
  'channel.tag_batch_set': 'Batch set tag for {{count}} channels',
  'channel.copy':
    'Copied channel (source ID: {{sourceId}}) to {{name}} (new ID: {{id}})',
  'channel.multi_key_manage':
    'Multi-key management {{action}} on channel (ID: {{id}})',
  'channel.upstream_apply':
    'Applied upstream model changes to channel (ID: {{id}})',
  'channel.upstream_apply_all':
    'Applied upstream model changes to {{count}} channels',
  'channel.upstream_detect_all':
    'Started upstream model update detection (task {{task_id}})',
  'channel.fix_abilities': 'Fixed channel abilities',
  'channel.fetch_models': 'Fetched upstream models',
  'channel.codex_refresh': 'Refreshed Codex credential (channel ID: {{id}})',
  'channel.codex_reset_usage': 'Reset Codex usage (channel ID: {{id}})',
  'channel.ollama_pull': 'Pulled Ollama model',
  'channel.ollama_pull_stream': 'Pulled Ollama model (streaming)',
  'channel.ollama_delete': 'Deleted Ollama model',
  'channel.upstream_detect': 'Detected upstream model updates',
  // Redemption codes
  'redemption.create':
    'Created {{count}} redemption codes named {{name}} ({{quota}} each)',
  'redemption.update': 'Updated a redemption code',
  'redemption.delete': 'Deleted a redemption code',
  'redemption.delete_invalid': 'Deleted invalid redemption codes',
  // Prefill groups
  'prefill_group.create': 'Created a prefill group',
  'prefill_group.update': 'Updated a prefill group',
  'prefill_group.delete': 'Deleted a prefill group',
  // Vendors
  'vendor.create': 'Created a vendor',
  'vendor.update': 'Updated a vendor',
  'vendor.delete': 'Deleted a vendor',
  // Model metadata
  'model.create': 'Created a model',
  'model.update': 'Updated a model',
  'model.delete': 'Deleted a model',
  'model.sync_upstream': 'Synced upstream models',
  // Subscriptions
  'subscription.plan_create': 'Created a subscription plan',
  'subscription.plan_update': 'Updated a subscription plan',
  'subscription.plan_auto_renew_disabled':
    'Turned off auto-renew for {{affected_count}} of {{active_count}} active subscriptions of plan {{plan_id}}',
  'subscription.plan_status_update':
    'Updated subscription plan status (ID: {{id}})',
  'subscription.plan_delete': 'Deleted subscription plan (ID: {{id}})',
  'subscription.bind': 'Bound a subscription',
  'subscription.plan_reset': 'Reset active subscriptions for plan {{plan_id}}',
  'subscription.user_plan_reset':
    'Reset active plan {{plan_id}} subscriptions for user {{target_user_id}}',
  'subscription.window_reset':
    'Reset subscription window {{window_index}} ({{window_unit}} {{window_value}}) for user {{target_user_id}}',
  'subscription.user_subscription_create':
    'Created a subscription for user (ID: {{id}})',
  'subscription.user_subscription_invalidate':
    'Invalidated user subscription (ID: {{id}})',
  'subscription.user_subscription_delete':
    'Deleted user subscription (ID: {{id}})',
  'subscription.user_subscription_purge':
    'Purged user subscription (ID: {{id}})',
  // Performance / ratio sync / system info / custom OAuth
  'performance.reset_stats': 'Reset performance statistics',
  'ratio_sync.fetch': 'Fetched upstream ratios',
  'system_info.delete_stale_instances': 'Deleted stale system instances',
  'system_info.delete_instance': 'Deleted system instance {{node_name}}',
  'custom_oauth.discovery': 'Fetched custom OAuth discovery',
  // Logs
  'log.clear': 'Cleared historical logs',
  'log.cleanup_start': 'Log cleanup task started.',
  // Image host (图床)
  'image.upload': 'Uploaded an image to the image library',
  'image.delete': 'Deleted image (ID: {{id}})',
  // Playground image host / space orders (用户云空间)
  'playground.image_cleanup':
    'Cleaned up playground images ({{deleted}} deleted)',
  'playground.order_complete':
    'Completed a playground space order (trade no: {{trade_no}})',
  'playground.order_reject':
    'Rejected a playground space order (trade no: {{trade_no}})',
  // Landing page theme (落地页主题)
  'home_page_theme.import':
    'Imported landing page theme {{theme_name}} (ID: {{theme_id}})',
  'home_page_theme.select': 'Selected landing page theme (ID: {{theme_id}})',
  'home_page_theme.manual_update': 'Updated the manual landing page preset',
  'home_page_theme.delete':
    'Deleted landing page theme {{theme_name}} (ID: {{theme_id}})',
  // Generic middleware fallback
  generic: '{{method}} {{route}}',
}

export const AUDIT_TEMPLATES: Record<string, string> = AUDIT_TEMPLATE_TABLE

/**
 * Render the localized content of an operation log from its structured
 * `other.op` descriptor. Returns null when the log has no recognized action,
 * letting callers fall back to the raw `content` field.
 */
export function renderAuditContent(
  other: LogOtherData | null | undefined,
  t: (key: string, opts?: Record<string, unknown>) => string
): string | null {
  const op = other?.op
  if (!op?.action) return null
  if (
    op.action === 'redemption.delete_batch' ||
    (op.action === 'redemption.delete' &&
      other?.audit_info?.route === '/api/redemption/batch')
  ) {
    if (other?.audit_info?.success === false) {
      return t('Failed to batch delete redemption codes')
    }
    const count = op.params?.count
    if (
      typeof count === 'number' &&
      Number.isSafeInteger(count) &&
      count >= 0
    ) {
      return t('Batch deleted {{count}} redemption codes', { count })
    }
    return t('Batch deleted redemption codes (count not recorded)')
  }
  const template = AUDIT_TEMPLATES[op.action]
  if (!template) return null
  const quotaOperation = buildQuotaAuditOperation(
    op.action,
    op.params ?? {},
    other?.audit_info?.success !== false,
    t
  )
  if (quotaOperation) {
    return `${quotaOperation.summary} · ${quotaOperation.description}`
  }
  const params = { ...(op.params ?? {}) }
  // `option.update` 只记录原始配置键（如 credit_score_setting.marker_analysis_internal_group），
  // 渲染时解析成设置表单已有的可读标签（如 标记分析组）；未知/动态键回退原键。
  if (op.action === 'option.update' && typeof params.key === 'string') {
    const labelKey = OPTION_KEY_LABELS[params.key]
    params.key = labelKey ? t(labelKey) : params.key
  }
  // 批量保存记的是逗号分隔的键名，逐个换成设置页的可读标签。
  if (op.action === 'option.update_bulk' && typeof params.keys === 'string') {
    params.keys = params.keys
      .split(',')
      .map((key) => {
        const trimmed = key.trim()
        const labelKey = OPTION_KEY_LABELS[trimmed]
        return labelKey ? t(labelKey) : trimmed
      })
      .join(', ')
  }
  // 自定义通知的 channels 记的是通道 key（web,email）；渲染成界面上的叫法再套模板。
  if (
    op.action === 'option.notification_deliver' &&
    typeof params.channels === 'string'
  ) {
    params.channels = params.channels
      .split(',')
      .map((key) => (key ? t(NOTIFY_CHANNEL_LABEL_KEYS[key] ?? key) : key))
      .join(' · ')
  }
  // 失败兜底审计（handler 手动埋点未触发的 generic/命名记录）没有业务参数；模板引用的
  // 占位符缺失时回退原始 content，避免渲染出空占位的句子。
  if (hasMissingTemplateParams(template, params)) return null
  return t(template, params as Record<string, unknown>)
}

const AUDIT_PLACEHOLDER_RE = /\{\{([^}]+)\}\}/g

function hasMissingTemplateParams(
  template: string,
  params: Record<string, unknown>
): boolean {
  for (const m of template.matchAll(AUDIT_PLACEHOLDER_RE)) {
    const key = m[1].trim().split(/[\s,]/)[0]
    if (!(key in params)) return true
  }
  return false
}

/**
 * The token name to show for a log. A log written without a token, such as a
 * channel test, carries a name the gateway stored as an English source key.
 */
export function logTokenName(
  log: Pick<UsageLog, 'token_id' | 'token_name'>,
  t: (key: string, opts?: Record<string, unknown>) => string
): string {
  return log.token_id === 0 ? t(log.token_name) : log.token_name
}

/**
 * These system messages used to carry a Chinese sentence as their source key.
 * Logs written back then still hold that key in `content_parts`, and the locale
 * files no longer contain it, so a non-Chinese viewer would see the raw Chinese
 * text. Map the old keys onto the current English ones.
 */
const LEGACY_LOG_CONTENT_KEYS: Record<string, string> = {
  额度池打卡成功: 'Quota pool check-in succeeded',
  额度池领取成功: 'Quota pool check-in succeeded',
  钓到一条鱼: 'Trap invite code hit',
  钓鱼码命中: 'Trap invite code hit',
  使用邀请码激活成功: 'Invite code activated',
  '蜜罐命中，账号已停用': 'Honeypot triggered, account disabled',
  '钓鱼码宽限期已过，账号已停用':
    'Trap invite code grace period expired, account disabled',
  '使用在线充值成功，充值金额: {{quota}}，支付金额：{{amount}}':
    'Online top-up succeeded: quota {{quota}}, paid {{amount}}',
  '管理员补单成功，充值金额: {{quota}}，支付金额：{{amount}}':
    'Order completed by admin: quota {{quota}}, paid {{amount}}',
}

/**
 * Render a log's `other.content_parts`, which the backend stores as English
 * source keys plus params so the text follows the viewer's language. Returns
 * null for logs written before structured content, letting callers fall back
 * to the raw `content` field.
 */
export function renderLogContent(
  other: LogOtherData | null | undefined,
  t: (key: string, opts?: Record<string, unknown>) => string
): string | null {
  const parts = other?.content_parts
  if (!Array.isArray(parts) || parts.length === 0) return null
  return parts
    .map((part) =>
      t(LEGACY_LOG_CONTENT_KEYS[part.key] ?? part.key, part.params)
    )
    .join(', ')
}
