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
import { Mail, Shield, Send, Link2, Unlink } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { SiGithub, SiWechat, SiLinux } from 'react-icons/si'
import { toast } from 'sonner'

import { IconDiscord } from '@/assets/brand-icons'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { createOAuthAuthorization } from '@/features/auth/api'
import {
  OAUTH_POPUP_CALLBACK_MESSAGE,
  OAUTH_POPUP_RESULT_MESSAGE,
} from '@/features/auth/constants'
import { watchOAuthPopupClosed } from '@/features/auth/lib/oauth-bind-window'
import {
  getOAuthSessionStorage,
  markOAuthRefreshPopup,
} from '@/features/auth/lib/oauth-callback-mode'
import {
  openOAuthPopup,
  type OAuthPopupCallback,
  type OAuthPopupExchange,
} from '@/features/auth/lib/oauth-popup'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import type { CustomOAuthProviderInfo } from '@/features/auth/types'
import { getSelfOAuthBindings, unbindCustomOAuth } from '@/features/profile/api'
import type {
  UserProfile,
  BindingItem,
  AccountSecurityResult,
} from '@/features/profile/types'
import { useDialogs } from '@/hooks/use-dialog'
import { useStatus } from '@/hooks/use-status'
import { api } from '@/lib/api'
import {
  buildOAuthAuthorizationUrl,
  indexCustomOAuthBindings,
  type CustomOAuthBinding,
} from '@/lib/oauth'
import {
  AuthOperationError,
  authRequestOptions,
  authResult,
} from '@/lib/secure-verification'

import { useAccountSecurity } from '../hooks/use-account-security'
import { EmailBindDialog } from './dialogs/email-bind-dialog'
import { WeChatBindDialog } from './dialogs/wechat-bind-dialog'

// ============================================================================
// Account Bindings Tab Component
// ============================================================================

interface AccountBindingsProps {
  profile: UserProfile | null
  onUpdate: () => void
}

type DialogKey = 'email' | 'wechat'

type PreparedOAuthBinding = AccountSecurityResult & {
  provider: string
  intent: 'bind' | 'refresh'
  state: string
  url: string
}

// The shared popup transport only stamps bind/verify markers. A LinuxDO trust
// level refresh re-consent uses the same handshake but stamps the refresh
// marker, so the callback page resolves to the refresh flow.
function openRefreshPopup(
  provider: string,
  state: string,
  url: string,
  signal: AbortSignal
): Promise<OAuthPopupExchange> {
  if (signal.aborted) return Promise.reject(signal.reason)
  const popup = window.open('', '_blank')
  if (!popup) {
    return Promise.reject(new AuthOperationError('OAuth pop-up was blocked'))
  }
  const controller = new AbortController()
  return new Promise((resolve, reject) => {
    let received = false
    let finished = false
    let stopCloseWatcher: () => void = () => undefined

    const cleanup = () => {
      window.removeEventListener('message', onMessage)
      signal.removeEventListener('abort', onAbort)
      stopCloseWatcher()
      window.clearTimeout(deadline)
    }
    const fail = (error: unknown) => {
      if (finished) return
      finished = true
      const failure = AuthOperationError.from(error)
      controller.abort(failure)
      cleanup()
      if (!popup.closed) popup.close()
      reject(failure)
    }
    const finish: OAuthPopupExchange['finish'] = (result) => {
      if (finished) return
      finished = true
      cleanup()
      if (!popup.closed) {
        popup.postMessage(
          {
            type: OAUTH_POPUP_RESULT_MESSAGE,
            intent: 'refresh',
            provider,
            state,
            ...result,
          },
          window.location.origin
        )
        popup.close()
      }
    }
    const onAbort = () => fail(signal.reason)
    const onMessage = (event: MessageEvent<unknown>) => {
      if (
        received ||
        finished ||
        event.origin !== window.location.origin ||
        event.source !== popup
      ) {
        return
      }
      const message = event.data as
        | (Partial<OAuthPopupCallback> & { type?: string; intent?: string })
        | null
      if (
        !message ||
        message.type !== OAUTH_POPUP_CALLBACK_MESSAGE ||
        message.intent !== 'refresh' ||
        message.provider !== provider ||
        message.state !== state
      ) {
        return
      }
      if (
        typeof message.code !== 'string' &&
        typeof message.error !== 'string'
      ) {
        return
      }
      received = true
      stopCloseWatcher()
      window.clearTimeout(deadline)
      window.removeEventListener('message', onMessage)
      resolve({
        callback: {
          provider,
          state,
          code: message.code,
          error: message.error,
          errorDescription:
            typeof message.errorDescription === 'string'
              ? message.errorDescription
              : undefined,
        },
        signal: controller.signal,
        finish,
      })
    }

    window.addEventListener('message', onMessage)
    signal.addEventListener('abort', onAbort, { once: true })
    stopCloseWatcher = watchOAuthPopupClosed(popup, () =>
      fail(
        new AuthOperationError(
          'OAuth authorization was cancelled.',
          'AUTH_CANCELLED'
        )
      )
    )
    const deadline = window.setTimeout(
      () =>
        fail(
          new AuthOperationError(
            'OAuth authorization timed out. Please try again.'
          )
        ),
      10 * 60_000
    )
    if (
      !markOAuthRefreshPopup(getOAuthSessionStorage(popup), provider, state)
    ) {
      fail(new AuthOperationError('OAuth popup storage is unavailable.'))
      return
    }
    popup.location.replace(url)
  })
}

export function AccountBindings({ profile, onUpdate }: AccountBindingsProps) {
  const { t } = useTranslation()
  const dialogs = useDialogs<DialogKey>()
  const { status, loading } = useStatus()
  const [customBindings, setCustomBindings] = useState<CustomOAuthBinding[]>([])
  const [unbindTarget, setUnbindTarget] = useState<CustomOAuthBinding | null>(
    null
  )
  const security = useAccountSecurity()
  const unbinding = security.pending
  const [preparedBinding, setPreparedBinding] =
    useState<PreparedOAuthBinding | null>(null)
  const bindingsLocked =
    security.pending || Boolean(preparedBinding) || dialogs.hasAnyOpen

  const customProviders = status?.custom_oauth_providers as
    | CustomOAuthProviderInfo[]
    | undefined
  const customBindingsByProviderId = useMemo(
    () => indexCustomOAuthBindings(customBindings),
    [customBindings]
  )

  const fetchCustomBindings = useCallback(async () => {
    if (!customProviders || customProviders.length === 0) return
    try {
      const res = await getSelfOAuthBindings()
      if (res.success && res.data) {
        setCustomBindings(res.data)
      }
    } catch {
      // ignore
    }
  }, [customProviders])

  useEffect(() => {
    fetchCustomBindings()
  }, [fetchCustomBindings])

  const handleUnbindCustom = async () => {
    if (!unbindTarget) return
    const target = unbindTarget
    setUnbindTarget(null)
    const result = await security.run(async (signal) => {
      const proof = await security.verify(
        {
          scope: 'account.binding.unbind',
          context: { provider_id: target.provider_id },
        },
        signal
      )
      return unbindCustomOAuth(target.provider_id, proof, signal)
    })
    if (result) {
      toast.success(
        t('Unbound {{provider}}', { provider: target.provider_name })
      )
      await fetchCustomBindings()
      onUpdate()
    }
  }

  const startOAuthBinding = async (provider: string) => {
    const prepared = await security.run(async (signal) => {
      const proof = await security.verify(
        { scope: 'account.binding.bind', context: { provider } },
        signal
      )
      const authorization = await createOAuthAuthorization(
        provider,
        'bind',
        undefined,
        signal,
        proof
      )
      return {
        provider,
        intent: 'bind' as const,
        state: authorization.state,
        url:
          authorization.authorizationUrl ??
          buildOAuthAuthorizationUrl(
            provider,
            authorization.state,
            status ?? {},
            {
              challenge: authorization.codeChallenge,
              method: authorization.codeChallengeMethod,
            }
          ),
        notification_warning: false,
      }
    })
    if (prepared) setPreparedBinding(prepared)
  }

  // LinuxDO trust-level refresh: silent while the stored refresh token is still
  // valid, otherwise re-consent through a popup stamped with the refresh marker.
  const startLinuxDoRefresh = async () => {
    const silent = await security.run(async (signal) => {
      const response = await api.post('/api/oauth/linuxdo/refresh', undefined, {
        ...authRequestOptions,
        signal,
      })
      if (response.data?.success) {
        return { notification_warning: false, reauth: false }
      }
      if (response.data?.code === 'reauth_required') {
        return { notification_warning: false, reauth: true }
      }
      throw new AuthOperationError(
        response.data?.message || t('Refresh failed')
      )
    })
    if (!silent) return
    if (!silent.reauth) {
      toast.success(t('LinuxDo trust level refreshed!'))
      onUpdate()
      return
    }

    const prepared = await security.run(async (signal) => {
      const authorization = await createOAuthAuthorization(
        'linuxdo',
        'refresh',
        undefined,
        signal
      )
      return {
        provider: 'linuxdo',
        intent: 'refresh' as const,
        state: authorization.state,
        url:
          authorization.authorizationUrl ??
          buildOAuthAuthorizationUrl(
            'linuxdo',
            authorization.state,
            status ?? {}
          ),
        notification_warning: false,
      }
    })
    if (prepared) setPreparedBinding(prepared)
  }

  const openBindingPopup = (
    prepared: PreparedOAuthBinding,
    signal: AbortSignal
  ): Promise<OAuthPopupExchange> => {
    if (prepared.intent === 'bind') {
      return openOAuthPopup({
        provider: prepared.provider,
        intent: 'bind',
        signal,
        prepare: async () => ({ state: prepared.state, url: prepared.url }),
      })
    }
    return openRefreshPopup(
      prepared.provider,
      prepared.state,
      prepared.url,
      signal
    )
  }

  // A separate user click opens the provider popup. Opening it after an async
  // verification response would otherwise be blocked by browsers such as Safari.
  const completeOAuthBinding = async () => {
    if (!preparedBinding) return
    const prepared = preparedBinding
    setPreparedBinding(null)
    const result = await security.run(async (signal) => {
      let exchange: OAuthPopupExchange | undefined
      try {
        exchange = await openBindingPopup(prepared, signal)
        const callback = exchange.callback
        const outcome = await authResult<AccountSecurityResult>(
          api.get(`/api/oauth/${prepared.provider}`, {
            ...authRequestOptions,
            singleUseAuthorization: true,
            disableDuplicate: true,
            signal: exchange.signal,
            params: {
              state: callback.state,
              code: callback.code,
              error: callback.error,
              error_description: callback.errorDescription,
            },
          })
        )
        exchange.signal.throwIfAborted()
        exchange.finish({ success: true })
        return outcome
      } catch (error) {
        const failure = AuthOperationError.from(
          exchange?.signal.aborted ? exchange.signal.reason : error
        )
        exchange?.finish({ success: false, message: failure.message })
        throw failure
      }
    })
    if (result) {
      toast.success(
        prepared.intent === 'refresh'
          ? t('LinuxDo trust level refreshed!')
          : t('Binding successful!')
      )
      onUpdate()
      if (prepared.intent === 'bind') await fetchCustomBindings()
    }
  }

  const handleBindCustomOAuth = (provider: CustomOAuthProviderInfo) =>
    startOAuthBinding(provider.slug)

  const closeDialogs = dialogs.closeAll
  useEffect(() => {
    setPreparedBinding(null)
    setUnbindTarget(null)
    closeDialogs()
  }, [security.sessionKey, closeDialogs])

  if (!profile || !status || loading) return null

  const bindings: BindingItem[] = [
    {
      id: 'email',
      label: t('Email'),
      icon: Mail,
      value: profile.email,
      isBound: Boolean(profile.email),
      isEnabled: true,
      onBind: () => dialogs.open('email'),
    },
    {
      id: 'wechat',
      label: t('WeChat'),
      icon: SiWechat as React.ComponentType<{ className?: string }>,
      value: undefined,
      isBound: Boolean(
        (profile as unknown as Record<string, unknown>).wechat_id
      ),
      isEnabled: status?.wechat_login || false,
      onBind: () => dialogs.open('wechat'),
    },
    {
      id: 'github',
      label: t('GitHub'),
      icon: SiGithub,
      value: (profile as unknown as Record<string, unknown>).github_id as
        | string
        | undefined,
      isBound: Boolean(
        (profile as unknown as Record<string, unknown>).github_id
      ),
      isEnabled: status?.github_oauth || false,
      onBind: () => void startOAuthBinding('github'),
    },
    {
      id: 'discord',
      label: t('Discord'),
      icon: IconDiscord,
      value: (profile as unknown as Record<string, unknown>).discord_id as
        | string
        | undefined,
      isBound: Boolean(
        (profile as unknown as Record<string, unknown>).discord_id
      ),
      isEnabled: status?.discord_oauth || false,
      onBind: () => void startOAuthBinding('discord'),
    },
    {
      id: 'oidc',
      label: t('OIDC'),
      icon: Shield,
      value: (profile as unknown as Record<string, unknown>).oidc_id as
        | string
        | undefined,
      isBound: Boolean((profile as unknown as Record<string, unknown>).oidc_id),
      isEnabled: status?.oidc_enabled || false,
      onBind: () => void startOAuthBinding('oidc'),
    },
    {
      id: 'telegram',
      label: t('Telegram'),
      icon: Send,
      value: (profile as unknown as Record<string, unknown>).telegram_id as
        | string
        | undefined,
      isBound: Boolean(
        (profile as unknown as Record<string, unknown>).telegram_id
      ),
      isEnabled: status?.telegram_oauth || false,
      onBind: () => void startOAuthBinding('telegram'),
    },
    {
      id: 'linuxdo',
      label: t('LinuxDO'),
      icon: SiLinux as React.ComponentType<{ className?: string }>,
      value: (() => {
        const linuxdoId = (profile as unknown as Record<string, unknown>)
          .linux_do_id as string | undefined
        if (!linuxdoId) return undefined
        const level = profile.linux_do_trust_level
        return level ? `${linuxdoId} · L${level}` : linuxdoId
      })(),
      // 隐私邮箱与账户邮箱并存，单独占一行，避免和等级挤在一起被截断。
      detail: profile.notify_email || undefined,
      isBound: Boolean(
        (profile as unknown as Record<string, unknown>).linux_do_id
      ),
      isEnabled: status?.linuxdo_oauth || false,
      onBind: () => void startOAuthBinding('linuxdo'),
    },
  ].filter((binding) => binding.isEnabled)

  return (
    <>
      <ul
        aria-label={t('Account Bindings')}
        className='grid grid-cols-1 gap-2 @md/content:grid-cols-2 @xl/content:grid-cols-3'
      >
        {bindings.map((binding) => {
          let actionLabel = t('Bind')
          if (binding.isBound && binding.id === 'email') {
            actionLabel = t('Change')
          } else if (binding.isBound) {
            actionLabel = t('Bound')
          }

          return (
            <li
              key={binding.id}
              className='flex min-w-0 items-center justify-between gap-2 rounded-lg border px-2.5 py-2'
            >
              <div className='flex min-w-0 items-center gap-2'>
                <div className='bg-muted shrink-0 rounded-md p-1.5'>
                  <binding.icon className='h-4 w-4' />
                </div>
                <div className='min-w-0'>
                  <div className='flex items-center gap-1.5'>
                    <p
                      className='truncate text-sm font-medium'
                      title={binding.label}
                    >
                      {binding.label}
                    </p>
                    {binding.isBound && (
                      <StatusBadge
                        label={t('Bound')}
                        variant='success'
                        copyable={false}
                      />
                    )}
                  </div>
                  <p
                    className='text-muted-foreground truncate text-xs'
                    title={binding.value}
                  >
                    {binding.value || t('Not bound')}
                  </p>
                  {binding.detail ? (
                    <p
                      className='text-muted-foreground truncate text-xs'
                      title={binding.detail}
                    >
                      {binding.detail}
                    </p>
                  ) : null}
                </div>
              </div>
              {binding.id === 'linuxdo' && binding.isBound ? (
                <Button
                  variant='outline'
                  size='sm'
                  className='h-7 shrink-0 px-2.5 text-xs'
                  onClick={() => void startLinuxDoRefresh()}
                  disabled={bindingsLocked}
                >
                  {t('Refresh level')}
                </Button>
              ) : (
                <Button
                  variant='outline'
                  size='sm'
                  className='h-7 shrink-0 px-2.5 text-xs'
                  onClick={binding.onBind}
                  disabled={
                    bindingsLocked ||
                    (binding.isBound && binding.id !== 'email')
                  }
                >
                  {actionLabel}
                </Button>
              )}
            </li>
          )
        })}
        {customProviders?.map((provider) => {
          const binding = customBindingsByProviderId.get(provider.id)
          const isBound = !!binding
          return (
            <li
              key={provider.id}
              className='flex min-w-0 items-center justify-between gap-2 rounded-lg border px-2.5 py-2'
            >
              <div className='flex min-w-0 items-center gap-2'>
                <div className='bg-muted shrink-0 rounded-md p-1.5'>
                  <Link2 className='h-4 w-4' />
                </div>
                <div className='min-w-0'>
                  <div className='flex items-center gap-1.5'>
                    <p
                      className='truncate text-sm font-medium'
                      title={provider.name}
                    >
                      {provider.name}
                    </p>
                    {isBound && (
                      <StatusBadge
                        label={t('Bound')}
                        variant='success'
                        copyable={false}
                      />
                    )}
                  </div>
                  <p className='text-muted-foreground truncate text-xs'>
                    {isBound
                      ? binding?.provider_user_id || t('Bound')
                      : t('Not bound')}
                  </p>
                </div>
              </div>
              {isBound ? (
                <Button
                  variant='ghost'
                  size='sm'
                  className='text-destructive h-7 shrink-0 px-2.5 text-xs'
                  onClick={() => setUnbindTarget(binding)}
                  disabled={bindingsLocked}
                >
                  <Unlink className='mr-1 h-3 w-3' />
                  {t('Unbind')}
                </Button>
              ) : (
                <Button
                  variant='outline'
                  size='sm'
                  className='h-7 shrink-0 px-2.5 text-xs'
                  onClick={() => void handleBindCustomOAuth(provider)}
                  disabled={bindingsLocked}
                >
                  {t('Bind')}
                </Button>
              )}
            </li>
          )
        })}
      </ul>

      {security.showVerification && (
        <SecureVerificationDialog {...security.verificationDialogProps} />
      )}
      <ConfirmDialog
        open={preparedBinding !== null}
        onOpenChange={(open) => {
          if (!open) setPreparedBinding(null)
        }}
        title={t('Continue account binding')}
        desc={t(
          'Your identity has been verified. Continue to the provider to finish linking your account.'
        )}
        handleConfirm={() => void completeOAuthBinding()}
        confirmText={t('Continue')}
      />
      {/* Custom OAuth Unbind Confirmation */}
      <ConfirmDialog
        open={!!unbindTarget}
        onOpenChange={(open) => !open && setUnbindTarget(null)}
        title={t('Confirm Unbind')}
        desc={t(
          'Are you sure you want to unbind {{provider}}? You will no longer be able to log in via this method.',
          {
            provider: unbindTarget?.provider_name || '',
          }
        )}
        confirmText={t('Confirm Unbind')}
        destructive
        handleConfirm={handleUnbindCustom}
        isLoading={unbinding}
      />

      {/* Email Bind Dialog */}
      <EmailBindDialog
        open={dialogs.isOpen('email')}
        onOpenChange={(open) =>
          open ? dialogs.open('email') : dialogs.close('email')
        }
        currentEmail={profile.email}
        onSuccess={onUpdate}
      />

      {/* WeChat Bind Dialog */}
      <WeChatBindDialog
        open={dialogs.isOpen('wechat')}
        qrCodeUrl={
          typeof status?.wechat_qrcode === 'string' ? status.wechat_qrcode : ''
        }
        onOpenChange={(open) =>
          open ? dialogs.open('wechat') : dialogs.close('wechat')
        }
        onSuccess={onUpdate}
      />
    </>
  )
}
