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
import type { ChannelAffinitySettings } from '../general/channel-affinity/types'
import type { SecuritySettings } from '../types'

export type RetrySettings = {
  RetryTimes: number
  AutomaticRetryStatusCodes: string
  ChannelCooldownEnabled: boolean
  ChannelCooldownThreshold: number
  ChannelCooldownSeconds: number
  RateLimitRetryBackoffEnabled: boolean
  RateLimitRetryBackoffBaseMS: number
  RateLimitRetryBackoffMaxMS: number
  RateLimitRetryBackoffJitterPct: number
}
export type HealthSettings = {
  ChannelDisableThreshold: string
  AutomaticDisableChannelEnabled: boolean
  AutomaticEnableChannelEnabled: boolean
  AutomaticDisableKeywords: string
  AutomaticDisableStatusCodes: string
  'monitor_setting.auto_test_channel_enabled': boolean
  'monitor_setting.auto_test_channel_minutes': number
  'monitor_setting.channel_test_concurrency': number
  'monitor_setting.channel_test_mode':
    | 'scheduled_all'
    | 'auto_ban_only'
    | 'passive_recovery'
  // 【muw 】探活覆盖全部模型 + 真实用户流量计入健康样本（上游新版沿用本项目 的监控开关）
  'monitor_setting.auto_test_all_models': boolean
  'monitor_setting.record_user_traffic': boolean
  // 【muw 】OpenCode Zen 免费档：补位工具只补 read（默认）/ 补全 CLI 全部 11 个
  'opencode_zen_setting.pad_all_tools': boolean
}
export type FilteringSettings = Pick<
  SecuritySettings,
  | 'CheckSensitiveEnabled'
  | 'CheckSensitiveOnPromptEnabled'
  | 'StopOnSensitiveEnabled'
  | 'SensitiveWords'
>
export type RequestPolicySettings = RetrySettings &
  HealthSettings &
  FilteringSettings &
  Pick<ChannelAffinitySettings, keyof ChannelAffinitySettings>

export const defaultRequestPolicySettings: RequestPolicySettings = {
  RetryTimes: 0,
  ChannelCooldownEnabled: true,
  ChannelCooldownThreshold: 3,
  ChannelCooldownSeconds: 30,
  RateLimitRetryBackoffEnabled: true,
  RateLimitRetryBackoffBaseMS: 300,
  RateLimitRetryBackoffMaxMS: 3000,
  RateLimitRetryBackoffJitterPct: 50,
  AutomaticRetryStatusCodes:
    '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
  ChannelDisableThreshold: '',
  AutomaticDisableChannelEnabled: false,
  AutomaticEnableChannelEnabled: false,
  AutomaticDisableKeywords: '',
  AutomaticDisableStatusCodes: '401',
  'monitor_setting.auto_test_channel_enabled': false,
  'monitor_setting.auto_test_channel_minutes': 10,
  'monitor_setting.channel_test_concurrency': 1,
  'monitor_setting.channel_test_mode': 'scheduled_all',
  // 【muw 】默认值（与后端 monitor_setting 默认一致）
  'monitor_setting.auto_test_all_models': false,
  'monitor_setting.record_user_traffic': false,
  'opencode_zen_setting.pad_all_tools': false,
  'channel_affinity_setting.enabled': false,
  'channel_affinity_setting.session_mode': '',
  'channel_affinity_setting.switch_on_success': true,
  'channel_affinity_setting.keep_on_channel_disabled': false,
  'channel_affinity_setting.max_entries': 100000,
  'channel_affinity_setting.default_ttl_seconds': 3600,
  'channel_affinity_setting.rules': '[]',
  CheckSensitiveEnabled: false,
  CheckSensitiveOnPromptEnabled: false,
  StopOnSensitiveEnabled: false,
  SensitiveWords: '',
}
