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
import { z } from 'zod'

// ============================================================================
// Channel Schema & Types
// ============================================================================

export const channelInfoSchema = z.object({
  is_multi_key: z.boolean().default(false),
  multi_key_size: z.number().default(0),
  multi_key_status_list: z.record(z.string(), z.number()).optional(),
  multi_key_disabled_reason: z.record(z.string(), z.string()).optional(),
  multi_key_disabled_time: z.record(z.string(), z.number()).optional(),
  multi_key_polling_index: z.number().default(0),
  multi_key_mode: z.enum(['random', 'polling']).default('random'),
})

export type ChannelInfo = z.infer<typeof channelInfoSchema>

// 渠道内模型设置（channel_model_settings 表）：无行 = 启用 + 上下文用模型默认。
export interface ChannelModelSetting {
  channel_id: number
  model: string
  enabled: boolean
  context_window: number | null
}

// 表单态：提交时随 channel payload 携带，channel_id 由后端覆盖。
export interface ChannelModelSettingForm {
  model: string
  enabled: boolean
  context_window: number | null | undefined
}

export const channelSchema = z.object({
  id: z.number(),
  type: z.number(),
  key: z.string(),
  openai_organization: z.string().nullish(),
  test_model: z.string().nullish(),
  status: z.number(), // 1: enabled, 0: manual disabled, 2: auto disabled
  name: z.string(),
  weight: z.number().nullish(),
  created_time: z.number(),
  test_time: z.number(),
  response_time: z.number(), // in milliseconds
  base_url: z.string().nullish(),
  other: z.string().default(''),
  balance: z.number().default(0), // in USD
  balance_updated_time: z.number(),
  models: z.string().default(''),
  group: z.string().default('default'),
  used_quota: z.number().default(0),
  model_mapping: z.string().nullish(),
  status_code_mapping: z.string().nullish(),
  priority: z.number().nullish(),
  auto_ban: z.number().nullish(),
  other_info: z.string().default(''),
  tag: z.string().nullish(),
  setting: z.string().nullish(),
  param_override: z.string().nullish(),
  header_override: z.string().nullish(),
  remark: z.string().default(''),
  max_input_tokens: z.number().default(0),
  channel_info: channelInfoSchema.default({
    is_multi_key: false,
    multi_key_size: 0,
    multi_key_polling_index: 0,
    multi_key_mode: 'random',
  }),
  settings: z.string().default('{}'), // other_settings JSON
  coding_plan_provider: z.string().nullish(), // 编码套餐厂商;空/未设置/"none" 都表示未启用余量监控
  coding_plan_key_masked: z.string().nullish(), // 套餐专用密钥的脱敏预览
  coding_plan_auto_control: z.boolean().nullish(), // 编码套餐自动启停开关
  coding_plan_disable_threshold: z.number().int().nullish(), // 禁用阈值(%) 用量 ≥ 该值禁用
  coding_plan_enable_threshold: z.number().int().nullish(), // 恢复阈值(%) 用量 < 该值恢复
  // 编码套餐余量分组指纹("厂商:密钥指纹"):同 key 多渠道共享同一值,前端据此合并成一张余量卡。
  coding_plan_quota_group: z.string().nullish(),
  // 凭证与渠道解耦:绑定的账户(>0 时 key/base_url 等凭证在账户上管理)
  account_id: z.number().default(0),
  account: z
    .object({
      id: z.number(),
      name: z.string(),
      type: z.number(),
      key_masked: z.string().default(''),
      status: z.number(),
      base_url: z.string().nullish(),
    })
    .nullish(),
  // 绑定关系视图（含渠道内停用的绑定）：渠道抽屉回显与编辑用；顺序即轮询顺序。
  // 绑定账户之间的分配方式（渠道自己的列，不受账户合并视图影响）
  account_mode: z.enum(['random', 'polling']).optional().nullish(),
  account_bindings: z
    .array(
      z.object({
        account_id: z.number(),
        enabled: z.boolean(),
        // 仅响应时下发：该账户配了代理（列表/抽屉打标记用）
        has_proxy: z.boolean().optional(),
        // 以下摘要字段仅响应时下发；请求提交只带 account_id + enabled
        name: z.string().optional(),
        type: z.number().optional(),
        status: z.number().optional(),
        key_masked: z.string().optional(),
        base_url: z.string().nullish(),
        // 编码套餐配置在账户上：渠道余量卡据此判断监控与显示自动控制状态
        coding_plan_provider: z.string().nullish(),
        coding_plan_auto_control: z.boolean().nullish(),
        // 账户自身的多 key 情况（列表里显示"这个账户有几把 key"）
        is_multi_key: z.boolean().optional(),
        key_enabled: z.number().optional(),
        key_total: z.number().optional(),
      })
    )
    .nullish(),
  model_settings: z
    .array(
      z.object({
        model: z.string(),
        enabled: z.boolean(),
        context_window: z.number().nullable().optional(),
      })
    )
    .optional(),
  // 渠道级重试：渠道自己的列（放 setting 里会被挂账户渠道的剥离逻辑丢掉）
  retry_enabled: z.boolean().optional(),
  retry_add_status_codes: z.string().optional(),
  retry_remove_status_codes: z.string().optional(),
  retry_times: z.number().nullable().optional(),
})

export type Channel = z.infer<typeof channelSchema>

// ============================================================================
// Channel Settings Types
// ============================================================================

export interface ChannelSettings {
  task_plugin_key?: string
  task_extend_plugin_keys?: string[]
  force_format?: boolean
  thinking_to_content?: boolean
  proxy?: string
  pass_through_body_enabled?: boolean
  responses_websocket_enabled?: boolean
  system_prompt?: string
  system_prompt_override?: boolean
  http_protocol?: 'auto' | 'http1' | string
  http2_connection_shards?: number
  ip_family?: 'prefer_v4' | 'prefer_v6' | 'only_v4' | 'only_v6' | string
  tls_insecure_skip_verify?: boolean
}

export interface ChannelOtherSettings {
  azure_responses_version?: string
  vertex_key_type?: 'json' | 'api_key'
  openrouter_enterprise?: boolean
  aws_key_type?: 'ak_sk' | 'api_key'
  allow_service_tier?: boolean
  disable_store?: boolean
  allow_safety_identifier?: boolean
  allow_include_obfuscation?: boolean
  allow_inference_geo?: boolean
  allow_speed?: boolean
  claude_beta_query?: boolean
  ollama_openai_chat?: boolean
  chat_via_responses?: boolean
  disable_task_polling_sleep?: boolean
  upstream_model_update_check_enabled?: boolean
  upstream_model_update_auto_sync_enabled?: boolean
  upstream_model_update_ignored_models?: string[]
  upstream_model_update_last_check_time?: number
  upstream_model_update_last_detected_models?: string[]
  advanced_custom?: AdvancedCustomConfig
}

export interface AdvancedCustomConfig {
  advanced_routes?: AdvancedCustomRoute[]
}

export interface AdvancedCustomRoute {
  incoming_path?: string
  upstream_path?: string
  converter?: AdvancedCustomConverter
  models?: string[]
  auth?: AdvancedCustomRouteAuth
  pass_through_body_enabled?: boolean
}

export interface AdvancedCustomRouteAuth {
  type?: AdvancedCustomAuthType
  name?: string
  value?: string
}

export type AdvancedCustomConverter =
  | 'none'
  | 'anthropic_messages_to_openai_chat_completions'
  | 'openai_chat_completions_to_anthropic_messages'
  | 'openai_chat_completions_to_openai_responses'
  | 'openai_responses_to_openai_chat_completions'
  | 'openai_responses_to_gemini_generate_content'
  | 'gemini_generate_content_to_openai_chat_completions'
  | 'openai_chat_completions_to_gemini_generate_content'

export type AdvancedCustomAuthType = 'none' | 'header' | 'query'

// ============================================================================
// API Response Types
// ============================================================================

export interface GetChannelsResponse {
  success: boolean
  message?: string
  data?: {
    items: Channel[]
    total: number
    page: number
    page_size: number
    type_counts?: Record<string, number>
  }
}

export interface SearchChannelsResponse {
  success: boolean
  message?: string
  data?: {
    items: Channel[]
    total: number
    type_counts?: Record<string, number>
  }
}

export interface GetChannelResponse {
  success: boolean
  message?: string
  data?: Channel
}

// ============================================================================
// Coding-Plan Quota Types
// ============================================================================

export interface CodingPlanTier {
  name: string
  utilization: number
  resets_at?: string | null
  // 原始数值(仅厂商返回时有,如 Kimi;智谱/MiniMax 只有百分比 → 缺省)
  limit?: number
  remaining?: number
  used?: number
}

export interface CodingPlanQuota {
  success: boolean
  error?: string
  level?: string
  // 上游查询失败时后端会回 tiers: null（此时 success=false，error 带原因）
  tiers: CodingPlanTier[] | null
  queried_at: number
}

export interface CodingPlanQuotaResponse {
  success: boolean
  message?: string
  data?: CodingPlanQuota
}

export interface ChannelOpsResponse {
  success: boolean
  message?: string
  data?: {
    retry_times: number
    request_policy?: {
      automatic_disable: boolean
      source: string
    }
  }
}

export interface ChannelTestResponse {
  success: boolean
  message?: string
  error_code?: string
  time?: number
  data?: {
    response_time?: number
    error?: string
  }
}

export interface ChannelBalanceResponse {
  success: boolean
  message?: string
  balance?: number
  currency?: string
  raw_response?: string
}

export interface FetchModelsResponse {
  success: boolean
  message?: string
  data?: string[]
}

export interface CopyChannelResponse {
  success: boolean
  message?: string
  data?: {
    id: number
  }
}

// ============================================================================
// Multi-Key Management Types
// ============================================================================

export interface KeyStatus {
  index: number
  status: number // 1: enabled, 2: manual disabled, 3: auto disabled
  disabled_time?: number
  reason?: string
  key_preview?: string
}

export type MultiKeyConfirmAction = {
  type:
    | 'enable'
    | 'disable'
    | 'delete'
    | 'enable-all'
    | 'disable-all'
    | 'delete-disabled'
  keyIndex?: number
}

export interface MultiKeyStatusResponse {
  success: boolean
  message?: string
  data?: {
    keys: KeyStatus[]
    total: number
    page: number
    page_size: number
    total_pages: number
    enabled_count: number
    manual_disabled_count: number
    auto_disabled_count: number
  }
}

// ============================================================================
// API Request Parameters
// ============================================================================

export type ChannelSortBy =
  | 'id'
  | 'name'
  | 'priority'
  | 'balance'
  | 'response_time'
  | 'test_time'

export type ChannelSortOrder = 'asc' | 'desc'

export interface GetChannelsParams {
  p?: number
  page_size?: number
  status?: string // 'enabled', 'disabled', or empty for all
  type?: number
  group?: string
  id_sort?: boolean
  tag_mode?: boolean
  sort_by?: ChannelSortBy
  sort_order?: ChannelSortOrder
}

export interface SearchChannelsParams {
  keyword?: string
  group?: string
  model?: string
  status?: string
  type?: number
  id_sort?: boolean
  tag_mode?: boolean
  sort_by?: ChannelSortBy
  sort_order?: ChannelSortOrder
  p?: number
  page_size?: number
}

export interface ChannelTestParams {
  test_model?: string
}

export interface CopyChannelParams {
  suffix?: string
  reset_balance?: boolean
}

export interface MultiKeyManageParams {
  channel_id: number
  action:
    | 'get_key_status'
    | 'disable_key'
    | 'enable_key'
    | 'enable_all_keys'
    | 'disable_all_keys'
    | 'delete_key'
    | 'delete_disabled_keys'
  key_index?: number
  page?: number
  page_size?: number
  status?: number // 1=enabled, 2=manual_disabled, 3=auto_disabled
}

export interface BatchDeleteParams {
  ids: number[]
}

export interface BatchSetTagParams {
  ids: number[]
  tag: string | null
}

export interface TagOperationParams {
  tag: string
  new_tag?: string
  priority?: number
  weight?: number
  model_mapping?: string
  models?: string
  groups?: string
}

// ============================================================================
// Form Data Types
// ============================================================================

export interface ChannelFormData {
  name: string
  type: number
  base_url: string
  key: string
  openai_organization?: string
  models: string
  group: string
  model_mapping?: string
  priority?: number
  weight?: number
  test_model?: string
  auto_ban?: number
  status: number
  status_code_mapping?: string
  tag?: string
  remark?: string
  setting?: string
  param_override?: string
  header_override?: string
  settings?: string
  other?: string
  // Multi-key specific
  multi_key_mode?: 'single' | 'batch' | 'multi_to_single'
  multi_key_type?: 'random' | 'polling'
  batch_add_set_key_prefix_2_name?: boolean
}

// ============================================================================
// Add Channel Request (special structure)
// ============================================================================

export interface AddChannelRequest {
  mode: 'single' | 'batch' | 'multi_to_single'
  /** 绑定共享账户(凭证与渠道解耦):>0 时凭证来自账户,仅 single 模式 */
  account_id?: number
  multi_key_mode?: 'random' | 'polling'
  batch_add_set_key_prefix_2_name?: boolean
  channel: Partial<Channel>
}
