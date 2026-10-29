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
  'notify_type' | 'notify_types' | 'notify_matrix' | 'channel_notify_enabled'
> & {
  notify_type: NotifyType
  notify_types: NotifyType[]
  /** 类型 → 该类型走哪些渠道；缺某类型表示沿用 notify_types 全量 */
  notify_matrix: Record<string, NotifyType[]>
  /** 未选择过时保持 undefined：后端按角色给默认值（仅 root 收渠道通知） */
  channel_notify_enabled?: boolean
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
  const legacyType = NOTIFICATION_METHODS.find(
    (method) => method.value === parsed.notify_type
  )?.value
  // 什么都没配：邮件 + 站内（与后端 EffectiveNotifyTypes 的默认保持一致）
  const notifyTypes: NotifyType[] =
    parsedTypes.length > 0
      ? parsedTypes
      : legacyType
        ? [legacyType]
        : ['email', 'web']
  // 站内消息不可关闭：存的是什么都要补回来（与后端 EffectiveNotifyTypes 同口径）
  if (!notifyTypes.includes('web')) notifyTypes.push('web')
  const notifyType = notifyTypes[0]
  // 矩阵：只保留已知类型与合法渠道，站内列一律补回（站点口径：不可关闭）
  const parsedMatrix = parsed.notify_matrix
  const notifyMatrix: Record<string, NotifyType[]> = {}
  if (parsedMatrix && typeof parsedMatrix === 'object') {
    for (const [type, list] of Object.entries(parsedMatrix)) {
      if (!Array.isArray(list)) continue
      const picked = list.filter((v): v is NotifyType =>
        knownTypes.has(v as NotifyType)
      )
      if (!picked.includes('web')) picked.push('web')
      notifyMatrix[type] = picked
    }
  }

  return {
    notify_type: notifyType,
    notify_types: notifyTypes,
    notify_matrix: notifyMatrix,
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
    // 未设置视为接收（与后端 quotaReminderDue 的口径一致）
    quota_warning_enabled: parsed.quota_warning_enabled ?? true,
    channel_notify_enabled: parsed.channel_notify_enabled,
  }
}
