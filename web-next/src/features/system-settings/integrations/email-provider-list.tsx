// @muw-owned
/* eslint-disable react-refresh/only-export-components -- 组件与它的常量/类型同文件是项目既有惯例 */
import { useQuery } from '@tanstack/react-query'
import { Gauge, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import { getEmailProviderUsage } from '../api'
import type { EmailProviderDraftValue } from './email-settings-schema'

type EmailProviderListProps = {
  value: EmailProviderDraftValue[]
  onChange: (next: EmailProviderDraftValue[]) => void
  disabled?: boolean
}

function createId(type: EmailProviderDraftValue['type']) {
  const uuid = globalThis.crypto?.randomUUID?.()
  return `${type}-${uuid ?? Date.now()}`
}

function formatResetTime(value: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

// 一条通道配没配齐：Resend 要密钥 + 发件地址，SMTP 要主机或账号。
// 站点级 SMTP 选项已经不再参与，多通道各算各的。
export function isEmailProviderConfigured(entry: EmailProviderDraftValue) {
  if (entry.type === 'smtp') {
    return entry.server.trim() !== '' || entry.account.trim() !== ''
  }
  const hasKey = entry.apiKeyConfigured || entry.apiKey.trim() !== ''
  return hasKey && entry.from.trim() !== ''
}

export function EmailProviderList({
  value,
  onChange,
  disabled,
}: EmailProviderListProps) {
  const { t } = useTranslation()
  const [editing, setEditing] = useState<EmailProviderDraftValue | null>(null)
  const [draft, setDraft] = useState<EmailProviderDraftValue | null>(null)
  // 额度只在打开时才查：密钥不出服务端，页面上只留数字
  const [usageTarget, setUsageTarget] =
    useState<EmailProviderDraftValue | null>(null)
  const usage = useQuery({
    queryKey: ['email-provider-usage', usageTarget?.id],
    queryFn: () => getEmailProviderUsage(String(usageTarget?.id)),
    enabled: Boolean(usageTarget?.id),
    retry: false,
    staleTime: 30_000,
  })

  const activeId = value.find((entry) => entry.active)?.id ?? ''

  const setActive = (id: string) => {
    onChange(value.map((entry) => ({ ...entry, active: entry.id === id })))
  }

  const openEditor = (entry: EmailProviderDraftValue) => {
    setEditing(entry)
    setDraft({ ...entry, apiKey: '', token: '' })
  }

  const closeEditor = () => {
    setEditing(null)
    setDraft(null)
  }

  const saveEditor = () => {
    if (!draft) return
    onChange(
      value.map((entry) =>
        entry.id === draft.id
          ? {
              ...draft,
              name: draft.name.trim(),
              from: draft.from.trim(),
              server: draft.server.trim(),
              account: draft.account.trim(),
              port: draft.port.trim(),
            }
          : entry
      )
    )
    closeEditor()
  }

  const addProvider = (type: EmailProviderDraftValue['type']) => {
    const entry: EmailProviderDraftValue = {
      id: createId(type),
      name: type === 'smtp' ? 'SMTP' : 'Resend',
      type,
      // 还没有任何一条在用（首条，或刚把在用的删掉）时，新加的这条直接用上
      active: !value.some((item) => item.active),
      apiKey: '',
      apiKeyConfigured: false,
      token: '',
      tokenConfigured: false,
      server: '',
      port: type === 'smtp' ? '587' : '',
      account: '',
      sslEnabled: false,
      startTlsEnabled: type === 'smtp',
      insecureSkipVerify: false,
      forceAuthLogin: false,
      from: '',
    }
    onChange([...value, entry])
    openEditor(entry)
  }

  const removeProvider = (id: string) => {
    const removed = value.find((entry) => entry.id === id)
    const rest = value.filter((entry) => entry.id !== id)
    // 删掉的是在用那条：把第一条已配置的顶上，别留下「一条都没在用」
    if (removed?.active && !rest.some((entry) => entry.active)) {
      const fallback = rest.findIndex((entry) =>
        isEmailProviderConfigured(entry)
      )
      if (fallback >= 0) {
        rest[fallback] = { ...rest[fallback], active: true }
      }
    }
    onChange(rest)
  }

  const securityMode = draft
    ? draft.sslEnabled
      ? 'ssl_tls'
      : draft.startTlsEnabled
        ? 'starttls'
        : 'none'
    : 'none'

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Label>{t('Email providers')}</Label>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button type='button' variant='outline' size='sm' />}
            disabled={disabled}
          >
            <Plus className='size-4' aria-hidden />
            {t('Add provider')}
          </DropdownMenuTrigger>
          <DropdownMenuContent align='end' className='w-40'>
            <DropdownMenuItem onClick={() => addProvider('resend')}>
              {t('Resend')}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => addProvider('smtp')}>
              {t('SMTP')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      {value.length === 0 ? (
        <p className='text-muted-foreground text-xs'>
          {t('No email provider yet')}
        </p>
      ) : (
        <RadioGroup
          value={activeId}
          onValueChange={setActive}
          disabled={disabled}
          className='gap-2'
        >
          {value.map((entry) => {
            const configured = isEmailProviderConfigured(entry)
            const title = entry.name.trim() || entry.type.toUpperCase()
            const summary =
              entry.type === 'resend'
                ? entry.from
                : [entry.server, entry.account].filter(Boolean).join(' · ')
            return (
              <div
                key={entry.id}
                className='flex items-center gap-3 rounded-lg border p-3'
              >
                <RadioGroupItem
                  value={entry.id}
                  id={`email-provider-${entry.id}`}
                  disabled={disabled || !configured}
                />
                <div className='min-w-0 flex-1 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <Label
                      htmlFor={`email-provider-${entry.id}`}
                      className='truncate text-sm font-medium'
                    >
                      {title}
                    </Label>
                    <Badge variant='outline'>{entry.type.toUpperCase()}</Badge>
                    <Badge variant={configured ? 'success' : 'warning'}>
                      {configured ? t('Configured') : t('Not configured')}
                    </Badge>
                    {entry.active ? (
                      <Badge variant='soft'>{t('Used for delivery')}</Badge>
                    ) : null}
                  </div>
                  {summary ? (
                    <p className='text-muted-foreground truncate text-xs'>
                      {summary}
                    </p>
                  ) : null}
                </div>
                {entry.type === 'resend' ? (
                  <Tooltip>
                    <TooltipTrigger
                      render={
                        <Button
                          type='button'
                          variant='ghost'
                          size='icon-sm'
                          disabled={disabled}
                          aria-label={t('Usage')}
                          onClick={() => setUsageTarget(entry)}
                        />
                      }
                    >
                      <Gauge className='size-4' aria-hidden />
                    </TooltipTrigger>
                    <TooltipContent>{t('Usage')}</TooltipContent>
                  </Tooltip>
                ) : null}
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        disabled={disabled}
                        aria-label={t('Edit')}
                        onClick={() => openEditor(entry)}
                      />
                    }
                  >
                    <Pencil className='size-4' aria-hidden />
                  </TooltipTrigger>
                  <TooltipContent>{t('Edit')}</TooltipContent>
                </Tooltip>
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        className='text-destructive'
                        disabled={disabled}
                        aria-label={t('Delete')}
                        onClick={() => removeProvider(entry.id)}
                      />
                    }
                  >
                    <Trash2 className='size-4' aria-hidden />
                  </TooltipTrigger>
                  <TooltipContent>{t('Delete')}</TooltipContent>
                </Tooltip>
              </div>
            )
          })}
        </RadioGroup>
      )}

      <Dialog
        open={editing !== null}
        onOpenChange={(open) => !open && closeEditor()}
      >
        <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>
              {editing?.type === 'smtp' ? t('Add SMTP') : t('Add Resend')}
            </DialogTitle>
            <DialogDescription>
              {editing?.type === 'smtp'
                ? t('Mail is sent through this server')
                : t('The domain must be verified in Resend')}
            </DialogDescription>
          </DialogHeader>
          {draft ? (
            <div className='space-y-4'>
              <div className='space-y-1.5'>
                <Label htmlFor='email-provider-name'>{t('Name')}</Label>
                <Input
                  id='email-provider-name'
                  value={draft.name}
                  disabled={disabled}
                  onChange={(event) =>
                    setDraft({ ...draft, name: event.target.value })
                  }
                />
              </div>

              {draft.type === 'resend' ? (
                <>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-from'>
                      {t('Sender email address')}
                    </Label>
                    <Input
                      id='email-provider-from'
                      type='email'
                      autoComplete='off'
                      placeholder='noreply@example.com'
                      value={draft.from}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, from: event.target.value })
                      }
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-key'>
                      {t('Resend API key')}
                    </Label>
                    <PasswordInput
                      id='email-provider-key'
                      autoComplete='new-password'
                      placeholder={t('Enter new token to update')}
                      value={draft.apiKey}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, apiKey: event.target.value })
                      }
                    />
                    <p className='text-muted-foreground text-xs'>
                      {draft.apiKeyConfigured
                        ? t('Leave blank to keep the existing key')
                        : t(
                            'Configure a Resend API key before enabling Resend'
                          )}
                    </p>
                  </div>
                </>
              ) : (
                <>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-server'>
                      {t('SMTP Host')}
                    </Label>
                    <Input
                      id='email-provider-server'
                      autoComplete='off'
                      placeholder={t('smtp.example.com')}
                      value={draft.server}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, server: event.target.value })
                      }
                    />
                  </div>
                  <div className='grid gap-3 sm:grid-cols-2'>
                    <div className='space-y-1.5'>
                      <Label htmlFor='email-provider-port'>{t('Port')}</Label>
                      <Input
                        id='email-provider-port'
                        type='number'
                        placeholder='587'
                        value={draft.port}
                        disabled={disabled}
                        onChange={(event) =>
                          setDraft({ ...draft, port: event.target.value })
                        }
                      />
                    </div>
                    <div className='space-y-1.5'>
                      <Label>{t('SMTP encryption')}</Label>
                      <RadioGroup
                        value={securityMode}
                        className='gap-2'
                        onValueChange={(next) =>
                          setDraft({
                            ...draft,
                            sslEnabled: next === 'ssl_tls',
                            startTlsEnabled: next === 'starttls',
                          })
                        }
                      >
                        <div className='flex items-center gap-2'>
                          <RadioGroupItem
                            value='none'
                            id='provider-smtp-none'
                          />
                          <Label
                            htmlFor='provider-smtp-none'
                            className='cursor-pointer font-normal'
                          >
                            {t('No encryption')}
                          </Label>
                        </div>
                        <div className='flex items-center gap-2'>
                          <RadioGroupItem
                            value='ssl_tls'
                            id='provider-smtp-ssl'
                          />
                          <Label
                            htmlFor='provider-smtp-ssl'
                            className='cursor-pointer font-normal'
                          >
                            {t('SSL/TLS')}
                          </Label>
                        </div>
                        <div className='flex items-center gap-2'>
                          <RadioGroupItem
                            value='starttls'
                            id='provider-smtp-starttls'
                          />
                          <Label
                            htmlFor='provider-smtp-starttls'
                            className='cursor-pointer font-normal'
                          >
                            {t('STARTTLS')}
                          </Label>
                        </div>
                      </RadioGroup>
                    </div>
                  </div>
                  <div className='flex items-center justify-between gap-3 rounded-md border px-3 py-2'>
                    <Label
                      htmlFor='provider-smtp-insecure'
                      className='text-sm font-normal'
                    >
                      {t('Skip SMTP TLS certificate verification')}
                    </Label>
                    <Switch
                      id='provider-smtp-insecure'
                      checked={draft.insecureSkipVerify}
                      disabled={disabled}
                      onCheckedChange={(checked) =>
                        setDraft({ ...draft, insecureSkipVerify: checked })
                      }
                    />
                  </div>
                  <div className='flex items-center justify-between gap-3 rounded-md border px-3 py-2'>
                    <Label
                      htmlFor='provider-smtp-login'
                      className='text-sm font-normal'
                    >
                      {t('Force AUTH LOGIN')}
                    </Label>
                    <Switch
                      id='provider-smtp-login'
                      checked={draft.forceAuthLogin}
                      disabled={disabled}
                      onCheckedChange={(checked) =>
                        setDraft({ ...draft, forceAuthLogin: checked })
                      }
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-account'>
                      {t('Username')}
                    </Label>
                    <Input
                      id='email-provider-account'
                      autoComplete='off'
                      placeholder={t('noreply@example.com')}
                      value={draft.account}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, account: event.target.value })
                      }
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-from-smtp'>
                      {t('From Address')}
                    </Label>
                    <Input
                      id='email-provider-from-smtp'
                      autoComplete='off'
                      placeholder={t('New API &lt;noreply@example.com&gt;')}
                      value={draft.from}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, from: event.target.value })
                      }
                    />
                    <p className='text-muted-foreground text-xs'>
                      {t('Leave blank to use the SMTP username')}
                    </p>
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor='email-provider-token'>
                      {t('Password / Access Token')}
                    </Label>
                    <PasswordInput
                      id='email-provider-token'
                      autoComplete='new-password'
                      placeholder={t('Enter new token to update')}
                      value={draft.token}
                      disabled={disabled}
                      onChange={(event) =>
                        setDraft({ ...draft, token: event.target.value })
                      }
                    />
                    <p className='text-muted-foreground text-xs'>
                      {draft.tokenConfigured
                        ? t('Leave blank to keep the existing credential')
                        : t('Fill in the SMTP password to authenticate')}
                    </p>
                  </div>
                </>
              )}
            </div>
          ) : null}
          <DialogFooter>
            <Button type='button' variant='ghost' onClick={closeEditor}>
              {t('Cancel')}
            </Button>
            <Button type='button' disabled={disabled} onClick={saveEditor}>
              {t('Done')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={usageTarget !== null}
        onOpenChange={(open) => !open && setUsageTarget(null)}
      >
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>{t('Usage')}</DialogTitle>
            <DialogDescription>
              {usageTarget?.name.trim() || 'Resend'}
            </DialogDescription>
          </DialogHeader>
          {usage.isPending ? (
            <p className='text-muted-foreground text-sm'>{t('Loading')}</p>
          ) : usage.isError ? (
            <p className='text-destructive text-sm'>
              {(usage.error as Error).message}
            </p>
          ) : usage.data ? (
            <div className='space-y-4 text-sm'>
              <div className='grid gap-3 sm:grid-cols-2'>
                <div>
                  <p className='text-muted-foreground text-xs'>
                    {t('Used today')}
                  </p>
                  <p className='font-medium'>
                    {`${usage.data.usage.daily_used} / ${usage.data.usage.daily_limit}`}
                  </p>
                  <p className='text-muted-foreground text-xs'>
                    {`${t('Resets at')} ${formatResetTime(usage.data.usage.daily_resets_at)}`}
                  </p>
                </div>
                <div>
                  <p className='text-muted-foreground text-xs'>
                    {t('Used this month')}
                  </p>
                  <p className='font-medium'>
                    {`${usage.data.usage.monthly_used} / ${usage.data.usage.monthly_limit}`}
                  </p>
                  <p className='text-muted-foreground text-xs'>
                    {`${t('Resets at')} ${formatResetTime(usage.data.usage.monthly_resets_at)}`}
                  </p>
                </div>
              </div>
              {usage.data.domains && usage.data.domains.length > 0 ? (
                <div className='space-y-1'>
                  <p className='text-xs font-medium'>{t('Sending domain')}</p>
                  {usage.data.domains.map((domain) => (
                    <div
                      key={domain.name}
                      className='flex items-center gap-2 text-xs'
                    >
                      <span className='font-mono'>{domain.name}</span>
                      <Badge variant={domain.sending ? 'success' : 'warning'}>
                        {domain.status}
                      </Badge>
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
          <DialogFooter>
            <Button
              type='button'
              variant='ghost'
              onClick={() => setUsageTarget(null)}
            >
              {t('Close')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
