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
import { EndpointSettingsSection } from '../general/endpoint-settings-section'
import { SystemBehaviorSection } from '../general/system-behavior-section'
import { UserPreferencePolicySection } from '../general/user-preference-policy-section'
import { EmailSettingsSection } from '../integrations/email-settings-section'
import { MonitoringSettingsSection } from '../integrations/monitoring-settings-section'
import { WorkerSettingsSection } from '../integrations/worker-settings-section'
import { LogSettingsSection } from '../maintenance/log-settings-section'
import { PerformanceSection } from '../maintenance/performance-section'
import { UpdateCheckerSection } from '../maintenance/update-checker-section'
import type { OperationsSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'
import { IpGeoSection } from './ip-geo-section'
import { ModelGuardSection } from './model-guard-section'
import { NotificationSection } from './notification-section'
import { VisualFallbackSection } from './visual-fallback-section'

const OPERATIONS_SECTIONS = [
  {
    id: 'behavior',
    titleKey: 'System Behavior',
    build: (settings: OperationsSettings) => (
      <SystemBehaviorSection
        defaultValues={{
          DefaultCollapseSidebar: settings.DefaultCollapseSidebar,
          DemoSiteEnabled: settings.DemoSiteEnabled,
          SelfUseModeEnabled: settings.SelfUseModeEnabled,
          AffiliateProgramEnabled: settings.AffiliateProgramEnabled,
          DefaultUserGroup: settings.DefaultUserGroup ?? 'default',
          UpstreamUserAgent: settings['general_setting.upstream_user_agent'],
        }}
      />
    ),
  },
  {
    id: 'user-policy',
    titleKey: 'User Preference Policy',
    build: (settings: OperationsSettings) => (
      <UserPreferencePolicySection
        defaultValues={{
          UserPreferencePolicy: settings.UserPreferencePolicy ?? '{}',
        }}
      />
    ),
  },
  {
    id: 'alerts',
    titleKey: 'Monitoring & Alerts',
    build: (settings: OperationsSettings) => (
      <MonitoringSettingsSection
        defaultValues={{
          QuotaRemindEnabled: settings.QuotaRemindEnabled,
          QuotaRemindThreshold: settings.QuotaRemindThreshold,
        }}
      />
    ),
  },
  {
    id: 'email',
    titleKey: 'SMTP Email',
    build: (settings: OperationsSettings) => (
      <EmailSettingsSection
        defaultValues={{
          EmailProviders: settings.EmailProviders,
        }}
      />
    ),
  },
  {
    id: 'worker',
    titleKey: 'Worker Proxy',
    build: (settings: OperationsSettings) => (
      <WorkerSettingsSection
        defaultValues={{
          WorkerUrl: settings.WorkerUrl,
          WorkerValidKey: settings.WorkerValidKey,
          WorkerAllowHttpImageRequestEnabled:
            settings.WorkerAllowHttpImageRequestEnabled,
        }}
      />
    ),
  },
  {
    id: 'logs',
    titleKey: 'Log Maintenance',
    build: (settings: OperationsSettings) => (
      <LogSettingsSection
        defaultValues={{
          LogConsumeEnabled: Boolean(settings.LogConsumeEnabled),
          'log_setting.user_export_enabled':
            settings['log_setting.user_export_enabled'] ?? true,
          'log_setting.max_range_days':
            settings['log_setting.max_range_days'] ?? 365,
        }}
      />
    ),
  },
  {
    id: 'performance',
    titleKey: 'Performance',
    build: (settings: OperationsSettings) => (
      <PerformanceSection
        defaultValues={{
          'performance_setting.disk_cache_enabled':
            settings['performance_setting.disk_cache_enabled'] ?? false,
          'performance_setting.disk_cache_threshold_mb':
            settings['performance_setting.disk_cache_threshold_mb'] ?? 10,
          'performance_setting.disk_cache_max_size_mb':
            settings['performance_setting.disk_cache_max_size_mb'] ?? 1024,
          'performance_setting.disk_cache_path':
            settings['performance_setting.disk_cache_path'] ?? '',
          'performance_setting.monitor_enabled':
            settings['performance_setting.monitor_enabled'] ?? false,
          'performance_setting.monitor_cpu_threshold':
            settings['performance_setting.monitor_cpu_threshold'] ?? 90,
          'performance_setting.monitor_memory_threshold':
            settings['performance_setting.monitor_memory_threshold'] ?? 90,
          'performance_setting.monitor_disk_threshold':
            settings['performance_setting.monitor_disk_threshold'] ?? 95,
        }}
        systemLoadEnabled={
          settings['console_setting.system_load_enabled'] ?? true
        }
      />
    ),
  },
  {
    // 离线 IP 归属地：数据源与开关落库，更新走热加载（无需重启容器）
    id: 'ip-geo',
    titleKey: 'IP Geolocation',
    build: () => <IpGeoSection />,
  },
  {
    id: 'visual-fallback',
    titleKey: 'Vision Fallback',
    build: (settings: OperationsSettings) => (
      <VisualFallbackSection
        defaultValues={{
          'visual_fallback_setting.enabled':
            settings['visual_fallback_setting.enabled'] ?? false,
          'visual_fallback_setting.model':
            settings['visual_fallback_setting.model'] ?? '',
          'visual_fallback_setting.prompt':
            settings['visual_fallback_setting.prompt'] ?? '',
          'visual_fallback_setting.supported_models':
            settings['visual_fallback_setting.supported_models'] ?? '',
        }}
      />
    ),
  },
  {
    // 通知目录：站点会发哪些通知、发给谁、模板长什么样、这一类要不要发
    id: 'notifications',
    titleKey: 'Notifications',
    build: () => <NotificationSection />,
  },
  {
    // 对外接口开关：按协议族关闭 relay 端点，403 拦在鉴权与计费之前
    id: 'endpoints',
    titleKey: 'Relay Endpoints',
    build: (settings: OperationsSettings) => (
      <EndpointSettingsSection
        defaultValues={{
          chat_completions:
            settings['endpoint_setting.chat_completions'] ?? true,
          responses: settings['endpoint_setting.responses'] ?? true,
          anthropic_messages:
            settings['endpoint_setting.anthropic_messages'] ?? true,
          gemini: settings['endpoint_setting.gemini'] ?? true,
          models: settings['endpoint_setting.models'] ?? true,
          embeddings: settings['endpoint_setting.embeddings'] ?? true,
          audio: settings['endpoint_setting.audio'] ?? true,
          images: settings['endpoint_setting.images'] ?? true,
          rerank: settings['endpoint_setting.rerank'] ?? true,
          misc: settings['endpoint_setting.misc'] ?? true,
        }}
      />
    ),
  },
  {
    // 模型自动禁用：时段 / 编码套餐余量触发，拦在选渠道之前，命中即 503
    id: 'model-guard',
    titleKey: 'Model auto-disable',
    build: () => <ModelGuardSection />,
  },
  {
    id: 'update-checker',
    titleKey: 'System maintenance',
    build: (
      _settings: OperationsSettings,
      currentVersion?: string | null,
      startTime?: number | null
    ) => (
      <UpdateCheckerSection
        currentVersion={currentVersion}
        startTime={startTime}
      />
    ),
  },
] as const

export type OperationsSectionId = (typeof OPERATIONS_SECTIONS)[number]['id']

const operationsRegistry = createSectionRegistry<
  OperationsSectionId,
  OperationsSettings,
  [string | null | undefined, number | null | undefined]
>({
  sections: OPERATIONS_SECTIONS,
  defaultSection: 'behavior',
  basePath: '/system-settings/operations',
  urlStyle: 'path',
})

export const OPERATIONS_SECTION_IDS = operationsRegistry.sectionIds
export const OPERATIONS_DEFAULT_SECTION = operationsRegistry.defaultSection
export const getOperationsSectionNavItems =
  operationsRegistry.getSectionNavItems
export const getOperationsSectionContent = operationsRegistry.getSectionContent
export const getOperationsSectionMeta = operationsRegistry.getSectionMeta
