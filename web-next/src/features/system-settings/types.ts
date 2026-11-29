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
export type SystemOption = {
  key: string
  value: string
}

export type SystemOptionKey = string

export type SystemOptionsResponse = {
  success: boolean
  message: string
  data: SystemOption[]
}

export type UpdateOptionRequest = {
  key: string
  value: string | boolean | number
}

export type UpdateOptionResponse = {
  success: boolean
  message: string
}

export type UpdateOptionsBulkRequest = {
  options: UpdateOptionRequest[]
}

export interface PasskeyDomainChange {
  rp_id: string
  legacy_rp_ids: string
  origins: string
  previous_rp_id: string
  effective_rp_id: string
  removed_rp_ids: string[]
  affected_credentials: number
  unknown_credentials: number
  confirmation_required: boolean
  removal_confirmation: string
}

export interface UpdatePasskeyDomainsRequest {
  rp_id: string
  legacy_rp_ids: string
  origins: string
  preview: boolean
  removal_confirmation?: string
}

export interface UpdatePasskeyDomainsResponse extends UpdateOptionResponse {
  code?: string
  data: PasskeyDomainChange
}

export type SystemTaskStatus = 'pending' | 'running' | 'succeeded' | 'failed'

export type SystemTask<
  TPayload = Record<string, unknown>,
  TState = Record<string, unknown>,
  TResult = Record<string, unknown>,
> = {
  id: number
  task_id: string
  type: string
  status: SystemTaskStatus
  active_key?: string
  payload?: TPayload
  state?: TState
  result?: TResult
  error?: string
  locked_by?: string
  locked_until?: number
  created_at: number
  updated_at: number
}

export type LogCleanupTaskPayload = {
  target_timestamp: number
  batch_size: number
}

export type LogCleanupTaskState = {
  total: number
  processed: number
  progress: number
  remaining: number
}

export type LogCleanupTaskResult = {
  deleted_count: number
}

export type LogCleanupTask = SystemTask<
  LogCleanupTaskPayload,
  LogCleanupTaskState,
  LogCleanupTaskResult
>

export type SystemTaskResponse<TTask = SystemTask | null> = {
  success: boolean
  message: string
  data?: TTask
}

export type SystemTaskListResponse = {
  success: boolean
  message: string
  data?: SystemTask[]
  total: number
}

export type SystemTaskFilters = {
  type?: string
  status?: SystemTaskStatus | ''
  scope?: 'active' | 'history'
  offset?: number
}

export type SiteSettings = {
  Notice: string
  SystemName: string
  Logo: string
  /** 分享预览图 URL(聊天/社交平台抓取时展示),存 option key ShareImage */
  ShareImage: string
  /** 站点描述(搜索结果与分享卡片的一句简介),存 option key SiteDescription */
  SiteDescription: string
  /** 全局背景图 URL(液态玻璃主题等消费),存 option key BackgroundImage */
  BackgroundImage: string
  /** 玻璃预设背景图遮罩强度(0~0.95 小数串),存 option key GlassMaskOpacity */
  GlassMaskOpacity: string
  /** 玻璃预设背景图整体亮度(系数小数串,1 = 原样),存 option key GlassBrightness */
  GlassBrightness: string
  /** 玻璃预设背景图模糊强度(px 整数串,0 = 原图),存 option key GlassBlur */
  GlassBlur: string
  Footer: string
  About: string
  HomePageContent: string
  ServerAddress: string
  TaskPublicAddress: string
  'general_setting.docs_link': string
  'legal.user_agreement': string
  'legal.privacy_policy': string
  HeaderNavModules: string
  SidebarModulesAdmin: string
  'console_setting.announcement_popup_enabled': boolean
  'console_setting.announcement_popup_duration': number
}

export type AuthSettings = {
  PasswordLoginEnabled: boolean
  PasswordRegisterEnabled: boolean
  EmailVerificationEnabled: boolean
  RegisterEnabled: boolean
  InviteCodeRegisterEnabled: boolean
  EmailDomainRestrictionEnabled: boolean
  EmailAliasRestrictionEnabled: boolean
  EmailDomainWhitelist: string
  MaxUserCount: string
  ServerAddress: string
  GitHubOAuthEnabled: boolean
  GitHubClientId: string
  GitHubClientSecret: string
  'discord.enabled': boolean
  'discord.client_id': string
  'discord.client_secret': string
  'oidc.enabled': boolean
  'oidc.display_name': string
  'oidc.client_id': string
  'oidc.client_secret': string
  'oidc.well_known': string
  'oidc.authorization_endpoint': string
  'oidc.token_endpoint': string
  'oidc.user_info_endpoint': string
  TelegramOAuthEnabled: boolean
  'telegram.client_id': string
  'telegram.client_secret': string
  TelegramBotToken: string
  TelegramBotName: string
  LinuxDOOAuthEnabled: boolean
  LinuxDOClientId: string
  LinuxDOClientSecret: string
  LinuxDOMinimumTrustLevel: string
  LinuxDOGroupMapping: string
  LinuxDOBlacklist: string
  LinuxDoRefreshEnabled: boolean
  LinuxDoRefreshIntervalHours: string
  WeChatAuthEnabled: boolean
  WeChatServerAddress: string
  WeChatServerToken: string
  WeChatAccountQRCodeImageURL: string
  TurnstileCheckEnabled: boolean
  TurnstileSiteKey: string
  TurnstileSecretKey: string
  'passkey.enabled': boolean
  'passkey.rp_display_name': string
  'passkey.rp_id': string
  'passkey.legacy_rp_ids': string
  'passkey.origins': string
  'passkey.allow_insecure_origin': boolean
  'passkey.user_verification': 'required' | 'preferred' | 'discouraged'
  'passkey.attachment_preference': '' | 'platform' | 'cross-platform'
}

export type ContentSettings = {
  'console_setting.announcements': string
  'console_setting.faq': string
  'console_setting.uptime_kuma_groups': string
  'console_setting.announcements_enabled': boolean
  'console_setting.faq_enabled': boolean
  'console_setting.uptime_kuma_enabled': boolean
  'console_setting.system_load_enabled': boolean
  DataExportEnabled: boolean
  DataExportDefaultTime: string
  DataExportInterval: number
  Chats: string
  DrawingEnabled: boolean
  MjNotifyEnabled: boolean
  MjAccountFilterEnabled: boolean
  MjForwardUrlEnabled: boolean
  MjModeClearEnabled: boolean
  MjActionCheckSuccessEnabled: boolean
  PlaygroundImageTTLDays: number
  UserSpaceInitialMB: number
  UserSpacePurchaseRatio: number
  UserSpaceMaxPurchaseMB: number
  UserSpaceMaxPurchasedMB: number
  UserSpaceGlobalMaxMB: number
}

export type ModelSettings = {
  'global.pass_through_request_enabled': boolean
  'global.thinking_model_blacklist': string
  'global.chat_completions_to_responses_policy': string
  'general_setting.ping_interval_enabled': boolean
  'general_setting.ping_interval_seconds': number
  'gemini.safety_settings': string
  'gemini.version_settings': string
  'gemini.supported_imagine_models': string
  'gemini.thinking_adapter_enabled': boolean
  'gemini.thinking_adapter_budget_tokens_percentage': number
  'gemini.function_call_thought_signature_enabled': boolean
  'gemini.remove_function_response_id_enabled': boolean
  'claude.model_headers_settings': string
  'claude.default_max_tokens': string
  'claude.thinking_adapter_enabled': boolean
  'claude.thinking_adapter_budget_tokens_percentage': number
  'grok.violation_deduction_enabled': boolean
  'grok.violation_deduction_amount': number
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  'billing_setting.billing_mode': string
  'billing_setting.billing_expr': string
  'billing_setting.plugin_billing_expr': string
  'tool_price_setting.prices': string
  TopupGroupRatio: string
  GroupRatio: string
  GroupDescriptions?: string
  GroupGroupRatio: string
  AutoGroups: string
  MaxTokenAutoGroups: number
  DefaultUseAutoGroup: boolean
  RetryTimes: number
  ChannelDisableThreshold: string
  AutomaticDisableChannelEnabled: boolean
  AutomaticEnableChannelEnabled: boolean
  AutomaticDisableKeywords: string
  AutomaticDisableStatusCodes: string
  AutomaticRetryStatusCodes: string
  'monitor_setting.auto_test_channel_enabled': boolean
  'monitor_setting.auto_test_channel_minutes': number
  'monitor_setting.channel_test_concurrency': number
  'monitor_setting.channel_test_mode':
    | 'scheduled_all'
    | 'auto_ban_only'
    | 'passive_recovery'
  'monitor_setting.auto_test_all_models': boolean
  'monitor_setting.record_user_traffic': boolean
  'channel_affinity_setting.enabled': boolean
  'channel_affinity_setting.switch_on_success': boolean
  'channel_affinity_setting.keep_on_channel_disabled': boolean
  'channel_affinity_setting.max_entries': number
  'channel_affinity_setting.default_ttl_seconds': number
  'channel_affinity_setting.rules': string
  SubscriptionAutoRenewEnabled: boolean
  SubscriptionPriorityEnabled: boolean
  SubscriptionGroupUpgradeEnabled: boolean
  SubscriptionExclusiveGroupEnabled: boolean
  SubscriptionGroupPriorities: string
  SubscriptionMaxSimultaneous: number
}

export type BillingSettings = {
  QuotaForNewUser: number
  QuotaForInviter: number
  QuotaForInvitee: number
  TopUpLink: string
  'quota_setting.enable_free_model_pre_consume': boolean
  'quota_setting.trust_quota_usd': number
  'quota_setting.pre_consume_multiplier': number
  QuotaPerUnit: number
  USDExchangeRate: number
  'general_setting.quota_display_type': string
  'general_setting.custom_currency_symbol': string
  'general_setting.custom_currency_exchange_rate': number
  DisplayInCurrencyEnabled: boolean
  DisplayTokenStatEnabled: boolean
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  'billing_setting.billing_mode': string
  'billing_setting.billing_expr': string
  'billing_setting.plugin_billing_expr': string
  'tool_price_setting.prices': string
  TopupGroupRatio: string
  GroupRatio: string
  GroupDescriptions?: string
  GroupGroupRatio: string
  AutoGroups: string
  MaxTokenAutoGroups: number
  DefaultUseAutoGroup: boolean
  PayAddress: string
  EpayId: string
  EpayKey: string
  Price: number
  MinTopUp: number
  CustomCallbackAddress: string
  PayMethods: string
  'payment_setting.amount_options': string
  'payment_setting.amount_discount': string
  'quota_pool_setting.enabled': boolean
  'quota_pool_setting.pool_period': string
  'quota_pool_setting.user_period': string
  'quota_pool_setting.amount_type': string
  'quota_pool_setting.amount': number
  'quota_pool_setting.min_amount': number
  'quota_pool_setting.max_amount': number
  'quota_pool_setting.pool_period_cap': number
  'quota_pool_setting.user_period_cap': number
  'quota_pool_setting.user_period_count_limit': number
  'quota_pool_setting.time_rule': string
  'quota_pool_setting.balance_mode': string
  'quota_pool_setting.balance_limit': number
  'quota_pool_setting.default_rate': number
  'quota_pool_setting.activity_tiers': string
  'quota_pool_setting.makeup_enabled': boolean
  'quota_pool_setting.makeup_milestone_days': number
  'quota_pool_setting.makeup_max_cards': number
  'quota_pool_setting.makeup_window_days': number
}

export type EmailProviderUsage = {
  daily_used: number
  daily_limit: number
  daily_resets_at: string
  monthly_used: number
  monthly_limit: number
  monthly_resets_at: string
  rate_limit: number
  rate_window: string
}

export type EmailProviderDomain = {
  name: string
  status: string
  sending: boolean
}

export type EmailProviderUsageResponse = {
  usage: EmailProviderUsage
  domains: EmailProviderDomain[] | null
}

export type OperationsSettings = {
  DefaultCollapseSidebar: boolean
  DemoSiteEnabled: boolean
  SelfUseModeEnabled: boolean
  AffiliateProgramEnabled: boolean
  DefaultUserGroup: string
  UserPreferencePolicy: string
  QuotaRemindEnabled: boolean
  QuotaRemindThreshold: string
  EmailProviders: string
  WorkerUrl: string
  WorkerValidKey: string
  WorkerAllowHttpImageRequestEnabled: boolean
  'general_setting.upstream_user_agent': string
  LogConsumeEnabled: boolean
  'log_setting.user_export_enabled': boolean
  'log_setting.max_range_days': number
  'performance_setting.disk_cache_enabled': boolean
  'performance_setting.disk_cache_threshold_mb': number
  'performance_setting.disk_cache_max_size_mb': number
  'performance_setting.disk_cache_path': string
  'performance_setting.monitor_enabled': boolean
  'performance_setting.monitor_cpu_threshold': number
  'performance_setting.monitor_memory_threshold': number
  'performance_setting.monitor_disk_threshold': number
  'console_setting.system_load_enabled': boolean
  'visual_fallback_setting.enabled': boolean
  'visual_fallback_setting.model': string
  'visual_fallback_setting.prompt': string
  'visual_fallback_setting.supported_models': string
  'endpoint_setting.chat_completions': boolean
  'endpoint_setting.responses': boolean
  'endpoint_setting.anthropic_messages': boolean
  'endpoint_setting.gemini': boolean
  'endpoint_setting.models': boolean
  'endpoint_setting.embeddings': boolean
  'endpoint_setting.audio': boolean
  'endpoint_setting.images': boolean
  'endpoint_setting.rerank': boolean
  'endpoint_setting.misc': boolean
}

export type SecuritySettings = {
  ModelRequestRateLimitEnabled: boolean
  ModelRequestRateLimitCount: number
  ModelRequestRateLimitSuccessCount: number
  ModelRequestRateLimitDurationMinutes: number
  ModelRequestRateLimitGroup: string
  CriticalRateLimitEnable: boolean
  CriticalRateLimitNum: number
  CriticalRateLimitDuration: number
  GlobalApiRateLimitEnable: boolean
  GlobalApiRateLimitNum: number
  GlobalApiRateLimitDuration: number
  GlobalWebRateLimitEnable: boolean
  GlobalWebRateLimitNum: number
  GlobalWebRateLimitDuration: number
  CheckSensitiveEnabled: boolean
  CheckSensitiveOnPromptEnabled: boolean
  StopOnSensitiveEnabled: boolean
  SensitiveWords: string
  'fetch_setting.enable_ssrf_protection': boolean
  'fetch_setting.allow_private_ip': boolean
  'fetch_setting.domain_filter_mode': boolean
  'fetch_setting.ip_filter_mode': boolean
  'fetch_setting.domain_list': string[]
  'fetch_setting.ip_list': string[]
  'fetch_setting.allowed_ports': number[]
  'fetch_setting.apply_ip_filter_for_domain': boolean
  'token_setting.max_user_tokens': number
  /** 激活页人机校验（PoW）难度：sha256 前导零位数，0 = 关闭 */
  PoWChallengeBits: number
  /** 钓鱼邀请码命中后的宽限秒数（下限 60） */
  InviteTrapGraceSeconds: number
  /** 激活页隐形蜜罐字段开关 */
  ActivationHoneypotEnabled: boolean
  /** 登录/注册/第三方登录入口的前置人机校验开关（默认关） */
  LoginChallengeEnabled: boolean
  'credit_score_setting.enabled': boolean
  'credit_score_setting.auto_freeze_enabled': boolean
  'credit_score_setting.full_score': number
  'credit_score_setting.freeze_threshold': number
  'credit_score_setting.deduction_upstream_violation': number
  'credit_score_setting.deduction_local_keyword': number
  'credit_score_setting.violation_markers': string
  'credit_score_setting.repeat_multiplier_enabled': boolean
  'credit_score_setting.repeat_multiplier_tiers': string
  'credit_score_setting.max_daily_deduction': number
  'credit_score_setting.recover_enabled': boolean
  'credit_score_setting.recover_per_day': number
  'credit_score_setting.pledge_points': number
  'credit_score_setting.pledge_cooldown_days': number
  'credit_score_setting.marker_analysis_enabled': boolean
  'credit_score_setting.marker_analysis_base_url': string
  'credit_score_setting.marker_analysis_api_key': string
  'credit_score_setting.marker_analysis_model': string
  'credit_score_setting.marker_analysis_internal_group': string
  'credit_score_setting.marker_analysis_threshold_enabled': boolean
  'credit_score_setting.marker_analysis_threshold_count': number
  'credit_score_setting.marker_analysis_request_interval_ms': number
  'credit_score_setting.marker_analysis_prompt': string
  'probe_guard_setting.enabled': boolean
  'probe_guard_setting.window_minutes': number
  'probe_guard_setting.min_models': number
  'probe_guard_setting.max_prompt_chars': number
  'probe_guard_setting.action': string
  'probe_guard_setting.notify_root': boolean
  'probe_guard_setting.cooldown_minutes': number
  'probe_guard_setting.cadence_enabled': boolean
  'probe_guard_setting.cadence_min_span_minutes': number
  'probe_guard_setting.cadence_max_gap_minutes': number
  'probe_guard_setting.cadence_min_requests': number
  'probe_guard_setting.cadence_max_distinct_prompts': number
  'probe_guard_setting.cadence_max_models': number
  'conversation_retention_setting.enabled': boolean
  'conversation_retention_setting.request_max_bytes': number
  'conversation_retention_setting.response_max_bytes': number
  'conversation_retention_setting.max_total_bytes': number
  'conversation_retention_setting.ttl_days': number
}

export type UpstreamChannel = {
  id: number
  name: string
  base_url: string
  status: number
  type?: number
}

export type RatioType =
  | 'model_ratio'
  | 'completion_ratio'
  | 'cache_ratio'
  | 'create_cache_ratio'
  | 'image_ratio'
  | 'audio_ratio'
  | 'audio_completion_ratio'
  | 'model_price'
  | 'billing_mode'
  | 'billing_expr'

export type RatioDifference = {
  current: number | string | null
  upstreams: Record<string, number | string | 'same'>
  confidence: Record<string, boolean>
}

export type DifferencesMap = Record<
  string,
  Partial<Record<RatioType, RatioDifference>>
>

export type PricingSyncValues = Partial<Record<RatioType, number | string>>
export type PricingSyncModels = Record<
  string,
  { current: PricingSyncValues; upstreams: Record<string, PricingSyncValues> }
>

export type UpstreamChannelsResponse = {
  success: boolean
  message: string
  data: UpstreamChannel[]
}

export type UpstreamConfig = {
  id: number
  name: string
  base_url: string
  endpoint: string
}

export type FetchUpstreamRatiosRequest = {
  include_unchanged?: boolean
  upstreams: UpstreamConfig[]
  timeout: number
}

export type TestResult = {
  name: string
  status: 'success' | 'error'
  error?: string
}

export type UpstreamRatiosResponse = {
  success: boolean
  message: string
  data: {
    differences: DifferencesMap
    prices: PricingSyncModels
    test_results: TestResult[]
  }
}
