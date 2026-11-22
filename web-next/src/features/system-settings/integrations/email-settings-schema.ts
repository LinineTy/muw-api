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

const providerDraft = z.object({
  id: z.string(),
  name: z.string(),
  type: z.enum(['smtp', 'resend']),
  active: z.boolean(),
  // Resend
  apiKey: z.string(),
  apiKeyConfigured: z.boolean(),
  // SMTP
  token: z.string(),
  tokenConfigured: z.boolean(),
  server: z.string(),
  port: z.string(),
  account: z.string(),
  sslEnabled: z.boolean(),
  startTlsEnabled: z.boolean(),
  insecureSkipVerify: z.boolean(),
  forceAuthLogin: z.boolean(),
  from: z.string(),
})

export const createEmailSchema = (t: (key: string) => string) =>
  z
    .object({
      // 一条通道一个条目；同一时间只有 active 那条在发信
      EmailProviders: z.array(providerDraft),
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
        // 换行和 NUL 都会破坏邮件头，逐项判断（正则里放控制字符会被 lint 拦）。
        const hasHeaderBreak = (value: string) =>
          /[\r\n]/.test(value) || value.includes('\0')
        const nameProblem =
          hasHeaderBreak(entry.name) || hasHeaderBreak(entry.from)
        if (nameProblem) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'name'],
            message: t(
              'Sender name must not contain line breaks or null characters'
            ),
          })
        }

        if (entry.type === 'resend') {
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
          return
        }

        if (entry.from.trim() !== '' && !isValidSender(entry.from)) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'from'],
            message: t('Enter a valid email or leave blank'),
          })
        }
        const port = entry.port.trim()
        if (
          port &&
          (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535)
        ) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'port'],
            message: t('Port must be a positive integer'),
          })
        }
        if (
          entry.active &&
          entry.server.trim() === '' &&
          entry.account.trim() === ''
        ) {
          context.addIssue({
            code: 'custom',
            path: ['EmailProviders', index, 'server'],
            message: t(
              'Enter an SMTP host or username before enabling this provider'
            ),
          })
        }
      })
    })

export type EmailFormValues = z.infer<ReturnType<typeof createEmailSchema>>
export type EmailProviderDraftValue = EmailFormValues['EmailProviders'][number]

// 设置接口送进来的是 JSON 字符串，表单里换成草稿数组
export type EmailSettingsDefaults = { EmailProviders: string }

// 设置接口里 EmailProviders 是 JSON 字符串，且密钥只回「配没配」。
export type EmailProviderOptionEntry = {
  id: string
  name: string
  type: 'smtp' | 'resend'
  active: boolean
  from?: string
  api_key_configured?: boolean
  token_configured?: boolean
  server?: string
  port?: number
  account?: string
  ssl_enabled?: boolean
  start_tls_enabled?: boolean
  insecure_skip_verify?: boolean
  force_auth_login?: boolean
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
      token: '',
      tokenConfigured: Boolean(entry.token_configured),
      server: entry.server ?? '',
      port: entry.port ? String(entry.port) : '',
      account: entry.account ?? '',
      sslEnabled: Boolean(entry.ssl_enabled),
      startTlsEnabled: Boolean(entry.start_tls_enabled),
      insecureSkipVerify: Boolean(entry.insecure_skip_verify),
      forceAuthLogin: Boolean(entry.force_auth_login),
      from: entry.from ?? '',
    }))
  } catch {
    return []
  }
}

// 提交形态：密钥/token 留空表示沿用原值，所以不带对应字段就不动库里的值。
export function serializeEmailProviders(entries: EmailProviderDraftValue[]) {
  return JSON.stringify(
    entries.map((entry) => ({
      id: entry.id,
      name: entry.name.trim(),
      type: entry.type,
      active: entry.active,
      from: entry.from.trim(),
      ...(entry.type === 'resend'
        ? {
            ...(entry.apiKey.trim() ? { api_key: entry.apiKey.trim() } : {}),
          }
        : {
            server: entry.server.trim(),
            port: Number(entry.port.trim() || 0),
            account: entry.account.trim(),
            ...(entry.token.trim() ? { token: entry.token.trim() } : {}),
            ssl_enabled: entry.sslEnabled,
            start_tls_enabled: entry.startTlsEnabled,
            insecure_skip_verify: entry.insecureSkipVerify,
            force_auth_login: entry.forceAuthLogin,
          }),
    }))
  )
}
