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
import type { TFunction } from 'i18next'
import { z } from 'zod'

import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'

import {
  REDEMPTION_TYPE,
  REDEMPTION_VALIDATION,
  getRedemptionFormErrorMessages,
} from '../constants'
import type { RedemptionFormData, Redemption } from '../types'

// ============================================================================
// Form Schema (use getRedemptionFormSchema(t) in components for i18n messages)
// ============================================================================

export function getRedemptionFormSchema(t: TFunction) {
  const msg = getRedemptionFormErrorMessages(t)
  return z.object({
    name: z
      .string()
      .min(REDEMPTION_VALIDATION.NAME_MIN_LENGTH, msg.NAME_LENGTH_INVALID)
      .max(REDEMPTION_VALIDATION.NAME_MAX_LENGTH, msg.NAME_LENGTH_INVALID),
    quota_dollars: z.number().min(0, t('Quota must be a positive number')),
    expired_time: z.date().nullable(),
    count: z
      .number()
      .min(REDEMPTION_VALIDATION.COUNT_MIN, msg.COUNT_INVALID)
      .max(REDEMPTION_VALIDATION.COUNT_MAX, msg.COUNT_INVALID)
      .optional(),
    type: z
      .number()
      .refine(
        (value) =>
          value === REDEMPTION_TYPE.TOPUP || value === REDEMPTION_TYPE.INVITE,
        t('Invalid code type')
      )
      .optional(),
    max_uses: z
      .number()
      .min(REDEMPTION_VALIDATION.MAX_USES_MIN, msg.MAX_USES_INVALID)
      .max(REDEMPTION_VALIDATION.MAX_USES_MAX, msg.MAX_USES_INVALID)
      .optional(),
    is_trap: z.boolean().optional(),
    assigned_user_id: z.number().int().min(0).optional(),
    listed: z.boolean().optional(),
    remark: z.string().max(200).optional(),
  })
}

export type RedemptionFormValues = {
  name: string
  quota_dollars: number
  expired_time: Date | null
  count?: number
  type?: number
  max_uses?: number
  is_trap?: boolean
  assigned_user_id?: number
  listed?: boolean
  remark?: string
}

// ============================================================================
// Form Defaults
// ============================================================================

export const REDEMPTION_FORM_DEFAULT_VALUES: RedemptionFormValues = {
  name: '',
  quota_dollars: 10,
  expired_time: null,
  count: 1,
  type: REDEMPTION_TYPE.TOPUP,
  max_uses: 1,
  is_trap: false,
  assigned_user_id: 0,
  listed: false,
  remark: '',
}

// ============================================================================
// Form Data Transformation
// ============================================================================

/**
 * Transform form data to API payload
 */
export function transformFormDataToPayload(
  data: RedemptionFormValues
): RedemptionFormData {
  const type = data.type ?? REDEMPTION_TYPE.TOPUP
  return {
    name: data.name,
    // 注册邀请码是纯门禁，不携带额度。
    quota:
      type === REDEMPTION_TYPE.INVITE
        ? 0
        : parseQuotaFromDollars(data.quota_dollars),
    expired_time: data.expired_time
      ? Math.floor(data.expired_time.getTime() / 1000)
      : 0,
    count: data.count || 1,
    type,
    max_uses: data.max_uses ?? 1,
    // 诱捕标记只对注册邀请码有意义。
    is_trap: type === REDEMPTION_TYPE.INVITE ? (data.is_trap ?? false) : false,
    // 邀请码不携带额度，也不出现在领取页。
    assigned_user_id:
      type === REDEMPTION_TYPE.INVITE ? 0 : (data.assigned_user_id ?? 0),
    listed:
      type === REDEMPTION_TYPE.INVITE ? false : (data.listed ?? false),
    remark: type === REDEMPTION_TYPE.INVITE ? '' : (data.remark ?? ''),
  }
}

/**
 * Transform redemption data to form defaults
 */
export function transformRedemptionToFormDefaults(
  redemption: Redemption
): RedemptionFormValues {
  return {
    name: redemption.name,
    quota_dollars: quotaUnitsToEditableAmount(redemption.quota),
    expired_time:
      redemption.expired_time > 0
        ? new Date(redemption.expired_time * 1000)
        : null,
    count: 1,
    type: redemption.type,
    max_uses: redemption.max_uses,
    is_trap: redemption.is_trap,
    assigned_user_id: redemption.assigned_user_id ?? 0,
    listed: redemption.listed ?? false,
    remark: redemption.remark ?? '',
  }
}
