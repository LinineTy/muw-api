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
import {
  DEFAULT_QUOTA_WARNING_THRESHOLD,
  NOTIFICATION_METHODS,
} from '../constants'
import type { NotifyType, UpdateUserSettingsRequest } from '../types'
import { parseUserSettings } from './format'

/** 设置表单的完整取值（各字段都已补齐默认值）。 */
export type UserSettingsForm = Omit<
  Required<UpdateUserSettingsRequest>,
  'notify_type' | 'notify_types'
> & {
  notify_type: NotifyType
  notify_types: NotifyType[]
}

export function normalizeUserSettings(setting?: string): UserSettingsForm {
  const parsed = parseUserSettings(setting)
  // 多选优先；老数据只有 notify_type 时兜底成单元素列表（保证至少一条通道）
  const knownTypes = new Set(NOTIFICATION_METHODS.map((m) => m.value))
  const parsedTypes = Array.isArray(parsed.notify_types)
    ? (parsed.notify_types.filter((v) =>
        knownTypes.has(v)
      ) as NotifyType[])
    : []
  const picked: NotifyType[] =
    parsedTypes.length > 0
      ? parsedTypes
      : [
          NOTIFICATION_METHODS.find(
            (method) => method.value === parsed.notify_type
          )?.value ?? 'email',
        ]
  // 站内消息是零配置底座：后端无条件落库，界面上按「固定开启」渲染，这里保证它始终在列表里
  const notifyTypes: NotifyType[] = picked.includes('web')
    ? picked
    : [...picked, 'web']
  const notifyType = notifyTypes[0]
  return {
    notify_type: notifyType,
    notify_types: notifyTypes,
    quota_warning_threshold:
      parsed.quota_warning_threshold ?? DEFAULT_QUOTA_WARNING_THRESHOLD,
    notification_email: parsed.notification_email ?? '',
    webhook_url: parsed.webhook_url ?? '',
    webhook_secret: parsed.webhook_secret ?? '',
    bark_url: parsed.bark_url ?? '',
    gotify_url: parsed.gotify_url ?? '',
    gotify_token: parsed.gotify_token ?? '',
    gotify_priority: parsed.gotify_priority ?? 5,
    accept_unset_model_ratio_model:
      parsed.accept_unset_model_ratio_model || false,
    record_ip_log: parsed.record_ip_log || false,
    upstream_model_update_notify_enabled:
      parsed.upstream_model_update_notify_enabled || false,
  }
}
