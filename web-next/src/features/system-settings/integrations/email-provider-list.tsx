// @muw-owned
import { useQuery } from '@tanstack/react-query'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'

import { getEmailProviderUsage } from '../api'

// 一条发信通道。apiKey 只在前端暂存：服务端永远只回「配没配」，
// 留空提交表示沿用原密钥。
export type EmailProviderDraft = {
  id: string
  name: string
  type: 'smtp' | 'resend'
  active: boolean
  apiKey: string
  apiKeyConfigured: boolean
  from: string
}

type EmailProviderListProps = {
  value: EmailProviderDraft[]
  onChange: (next: EmailProviderDraft[]) => void
  disabled?: boolean
  smtpConfigured: boolean
}

function createId(type: EmailProviderDraft['type']) {
  const uuid = globalThis.crypto?.randomUUID?.()
  return `${type}-${uuid ?? Date.now()}`
}

function formatResetTime(value: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

export function isEmailProviderConfigured(
  entry: EmailProviderDraft,
  smtpConfigured: boolean
) {
  if (entry.type === 'smtp') return smtpConfigured
  const hasKey = entry.apiKeyConfigured || entry.apiKey.trim() !== ''
  return hasKey && entry.from.trim() !== ''
}

export function EmailProviderList({
  value,
  onChange,
  disabled,
  smtpConfigured,
}: EmailProviderListProps) {
  const { t } = useTranslation()
  const [editing, setEditing] = useState<EmailProviderDraft | null>(null)
  const [draft, setDraft] = useState<EmailProviderDraft | null>(null)
  // 额度只在打开时才查：密钥不出服务端，页面上只留数字
  const [usageTarget, setUsageTarget] = useState<EmailProviderDraft | null>(
    null
  )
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

  const openEditor = (entry: EmailProviderDraft) => {
    setEditing(entry)
    setDraft({ ...entry, apiKey: '' })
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
          ? { ...draft, name: draft.name.trim(), from: draft.from.trim() }
          : entry
      )
    )
    closeEditor()
  }

  const addProvider = (type: EmailProviderDraft['type']) => {
    const entry: EmailProviderDraft = {
      id: createId(type),
      name: type === 'smtp' ? 'SMTP' : 'Resend',
      type,
      active: false,
      apiKey: '',
      apiKeyConfigured: false,
      from: '',
    }
    onChange([...value, entry])
    openEditor(entry)
  }

  const removeProvider = (id: string) => {
    onChange(value.filter((entry) => entry.id !== id))
  }

  const hasSmtp = value.some((entry) => entry.type === 'smtp')

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <Label>{t('Email providers')}</Label>
        <div className='flex gap-2'>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={disabled}
            onClick={() => addProvider('resend')}
          >
            {t('Add Resend')}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={disabled || hasSmtp}
            onClick={() => addProvider('smtp')}
          >
            {t('Add SMTP')}
          </Button>
        </div>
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
            const configured = isEmailProviderConfigured(entry, smtpConfigured)
            const title = entry.name.trim() || entry.type.toUpperCase()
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
                  {entry.type === 'resend' && entry.from.trim() !== '' ? (
                    <p className='text-muted-foreground truncate text-xs'>
                      {entry.from}
                    </p>
                  ) : null}
                  {entry.type === 'smtp' && !smtpConfigured ? (
                    <p className='text-muted-foreground text-xs'>
                      {t('Fill the SMTP settings below to use this provider')}
                    </p>
                  ) : null}
                </div>
                {entry.type === 'resend' ? (
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    disabled={disabled}
                    onClick={() => setUsageTarget(entry)}
                  >
                    {t('Usage')}
                  </Button>
                ) : null}
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  disabled={disabled}
                  onClick={() => openEditor(entry)}
                >
                  {t('Edit')}
                </Button>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='text-destructive'
                  disabled={disabled}
                  onClick={() => removeProvider(entry.id)}
                >
                  {t('Delete')}
                </Button>
              </div>
            )
          })}
        </RadioGroup>
      )}

      <Dialog
        open={editing !== null}
        onOpenChange={(open) => !open && closeEditor()}
      >
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>
              {editing?.type === 'smtp' ? t('Add SMTP') : t('Add Resend')}
            </DialogTitle>
            <DialogDescription>
              {editing?.type === 'smtp'
                ? t('Fill the SMTP settings below to use this provider')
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
              ) : null}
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
