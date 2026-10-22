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
import { ExternalLink } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { formatTimestampToDate } from '@/lib/format'

import { probeAccountCodingPlanCredential } from '../api'
import type { AccountCodingPlanProbe } from '../types'

const CONSOLE_URL = 'https://open-design.ai/cloud/dashboard'
const SESSION_COOKIE = '__Secure-better-auth.session_token='

/**
 * 从粘贴内容里取出会话 token。
 *
 * OpenDesign 的会话 Cookie 是 httpOnly，页面脚本读不到，所以只能让用户从 DevTools
 * 里复制（整段 "Copy as cURL" 或单独一个 Cookie 值都行）。这里把 token 抽出来，
 * 其余内容丢掉，避免把 UA、referer 之类一起存进账户。
 */
export function extractOpenDesignToken(raw: string): string {
  const text = raw.trim()
  if (!text) return ''
  const at = text.indexOf(SESSION_COOKIE)
  if (at === -1) return text
  const rest = text.slice(at + SESSION_COOKIE.length)
  return rest.split(/[;'"\s\\]/)[0] ?? ''
}

export function OpenDesignAuthorizeDialog({
  open,
  onOpenChange,
  onAuthorized,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onAuthorized: (
    credential: string,
    probe: AccountCodingPlanProbe
  ) => void
}) {
  const { t } = useTranslation()
  const [raw, setRaw] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const close = () => {
    onOpenChange(false)
    setRaw('')
    setError(null)
  }

  const submit = async () => {
    const token = extractOpenDesignToken(raw)
    if (!token) {
      setError(t('Paste the console cookie or a copied request first'))
      return
    }
    setBusy(true)
    setError(null)
    try {
      const probe = await probeAccountCodingPlanCredential('opendesign', token)
      if (!probe.success || !probe.credential) {
        setError(probe.error || t('Credential rejected'))
        return
      }
      onAuthorized(probe.credential, probe)
      toast.success(
        probe.account
          ? t('Authorized as {{account}}', { account: probe.account })
          : t('Credential verified')
      )
      close()
    } catch (err) {
      setError(err instanceof Error ? err.message : t('Credential rejected'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) close()
        else onOpenChange(true)
      }}
      title={t('Authorize OpenDesign')}
      description={t(
        'The console session cookie is httpOnly, so it cannot be read by this page — sign in and copy a request instead.'
      )}
      contentClassName='sm:max-w-lg'
      footer={
        <>
          <Button type='button' variant='outline' size='sm' onClick={close}>
            {t('Cancel')}
          </Button>
          <Button type='button' size='sm' disabled={busy} onClick={submit}>
            {t('Verify and fill')}
          </Button>
        </>
      }
    >
      <div className='flex flex-col gap-4'>
        <ol className='text-muted-foreground list-decimal space-y-1.5 pl-4 text-xs'>
          <li>
            {t('Open the console and sign in')}
            {' — '}
            <a
              href={CONSOLE_URL}
              target='_blank'
              rel='noreferrer'
              className='text-primary inline-flex items-center gap-1 hover:underline'
            >
              {t('Open console')}
              <ExternalLink className='size-3' />
            </a>
          </li>
          <li>
            {t(
              'In DevTools → Network, right-click any amr-api request and choose Copy as cURL'
            )}
          </li>
          <li>{t('Paste it below, then verify')}</li>
        </ol>
        <div className='space-y-1.5'>
          <Input
            value={raw}
            onChange={(e) => {
              setRaw(e.target.value)
              setError(null)
            }}
            placeholder={t('Paste the cURL or cookie here')}
            className='font-mono text-xs'
          />
          {error ? (
            <p className='text-destructive text-xs'>{error}</p>
          ) : (
            <p className='text-muted-foreground text-xs'>
              {t('Only the session token is kept; the rest is discarded.')}
            </p>
          )}
        </div>
      </div>
    </Dialog>
  )
}

/** 授权成功后的摘要（账号 + 会话到期）。 */
export function formatAuthorizedSummary(
  probe: AccountCodingPlanProbe
): string | null {
  if (!probe.account) return null
  return probe.account
}

/** 会话到期时间的展示口径与站内其他时间一致。 */
export function formatSessionExpiry(expiresAt?: string): string {
  if (!expiresAt) return '—'
  const ms = new Date(expiresAt).getTime()
  if (Number.isNaN(ms)) return expiresAt
  return formatTimestampToDate(ms, 'milliseconds')
}
