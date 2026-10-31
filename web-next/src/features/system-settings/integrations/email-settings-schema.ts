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
import * as z from 'zod'

// 发件地址允许两种写法：纯邮箱，或 `显示名 <邮箱>`。后端用 mail.ParseAddress 校验，
// 这里的正则只用来在保存前拦住明显写错的值。
const EMAIL_ONLY = /^[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+$/
const NAMED_ADDRESS = /^(.*?)\s*<([^<>]+)>$/

function isValidSender(value: string) {
  const trimmed = value.trim()
  if (EMAIL_ONLY.test(trimmed)) return true
  const named = trimmed.match(NAMED_ADDRESS)
  return Boolean(named && EMAIL_ONLY.test(named[2].trim()))
}

export const createEmailSchema = (t: (key: string) => string) =>
  z
    .object({
      // 一条通道一个条目；同一时间只有 active 那条在发信
      EmailProviders: z.array(
        z.object({
          id: z.string(),
          name: z.string(),
          type: z.enum(['smtp', 'resend']),
          active: z.boolean(),
          apiKey: z.string(),
          apiKeyConfigured: z.boolean(),
          from: z.string(),
        })
      ),
      SMTPServer: z.string(),
      SMTPPort: z.string(),
      SMTPAccount: z.string(),
      SMTPFrom: z.string(),
      SMTPToken: z.string(),
      SMTPSSLEnabled: z.boolean(),
      SMTPStartTLSEnabled: z.boolean(),
      SMTPInsecureSkipVerify: z.boolean(),
      SMTPForceAuthLogin: z.boolean(),
      QuotaRemindEnabled: z.boolean(),
      // Entered as a display amount; stored in quota units.
      QuotaRemindThreshold: z.string().refine((value) => {
        const trimmed = value.trim()
        if (!trimmed) return true
        return Number.isFinite(Number(trimmed)) && Number(trimmed) >= 0
      }, t('Must be greater than or equal to 0')),
    })
    .superRefine((values, context) => {
      if (values.EmailProviders.filter((entry) => entry.active).length > 1) {
        context.addIssue({
          code: 'custom',
          path: ['EmailProviders'],
          message: t('Only one provider can be active'),
        })
      }

      values.EmailProviders.forEach((entry, index) => {
        if (entry.type !== 'resend') return
        if (!isValidSender(entry.from)) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'from'],
            message: t('Enter a valid sender email address'),
          })
        }
        if (entry.active && !entry.apiKeyConfigured && !entry.apiKey.trim()) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'apiKey'],
            message: t('Configure a Resend API key before enabling Resend'),
          })
        }
        if (/[\r\n\0]/.test(entry.name) || /[\r\n\0]/.test(entry.from)) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'name'],
            message: t(
              'Sender name must not contain line breaks or null characters'
            ),
          })
        }
      })

      const port = values.SMTPPort.trim()
      if (
        port &&
        (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535)
      ) {
        context.addIssue({
          code: 'custom',
          path: ['SMTPPort'],
          message: t('Port must be a positive integer'),
        })
      }
      const from = values.SMTPFrom.trim()
      if (from && !EMAIL_ONLY.test(from)) {
        context.addIssue({
          code: 'custom',
          path: ['SMTPFrom'],
          message: t('Enter a valid email or leave blank'),
        })
      }
    })

export type EmailFormValues = z.infer<ReturnType<typeof createEmailSchema>>
// 设置接口送进来的是 JSON 字符串，表单里换成草稿数组
export type EmailSettingsDefaults = Omit<EmailFormValues, 'EmailProviders'> & {
  EmailProviders: string
}
export type EmailProviderDraftValue = EmailFormValues['EmailProviders'][number]

// 设置接口里 EmailProviders 是 JSON 字符串，且密钥只回「配没配」。
export type EmailProviderOptionEntry = {
  id: string
  name: string
  type: 'smtp' | 'resend'
  active: boolean
  from?: string
  api_key_configured?: boolean
}

export function parseEmailProviderDefaults(
  raw: string
): EmailProviderDraftValue[] {
  if (!raw.trim()) return []
  try {
    const parsed = JSON.parse(raw) as EmailProviderOptionEntry[]
    if (!Array.isArray(parsed)) return []
    return parsed.map((entry) => ({
      id: entry.id,
      name: entry.name ?? '',
      type: entry.type,
      active: Boolean(entry.active),
      apiKey: '',
      apiKeyConfigured: Boolean(entry.api_key_configured),
      from: entry.from ?? '',
    }))
  } catch {
    return []
  }
}

// 提交形态：密钥留空表示沿用原值，所以不带 api_key 字段就不动库里的密钥。
export function serializeEmailProviders(entries: EmailProviderDraftValue[]) {
  return JSON.stringify(
    entries.map((entry) => ({
      id: entry.id,
      name: entry.name.trim(),
      type: entry.type,
      active: entry.active,
      from: entry.from.trim(),
      ...(entry.apiKey.trim() ? { api_key: entry.apiKey.trim() } : {}),
    }))
  )
}
