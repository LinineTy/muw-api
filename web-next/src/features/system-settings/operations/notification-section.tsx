// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { useStatus } from '@/hooks/use-status'
import { api } from '@/lib/api'

import { SettingsSection } from '../components/settings-section'

import { NotifyAccountsDialog } from './notification-accounts'

/**
 * 条目卡里的一条事实：小标签 + 值，条目之间用竖线分隔。
 * 收件人是长句，允许换行；其余单行截断。
 */
function NotifyFact(props: {
  label: string
  value: React.ReactNode
  wrap?: boolean
}) {
  return (
    <span className='inline-flex min-w-0 items-baseline gap-1.5 text-xs not-first:border-s not-first:ps-3'>
      <span className='text-muted-foreground shrink-0'>{props.label}</span>
      <span
        className={
          props.wrap
            ? 'text-foreground min-w-0 whitespace-normal'
            : 'text-foreground min-w-0 truncate'
        }
      >
        {props.value}
      </span>
    </span>
  )
}

type NotifyVar = { name: string; label: string; sample: string }

type NotifyOverride = {
  disabled?: boolean
  subject?: string
  body?: string
}

type NotifyStats = { total: number; unread: number; last_at: number }

type NotifyTypeEntry = {
  type: string
  audience: 'user' | 'admin'
  title: string
  trigger: string
  recipients: string
  channels: string[]
  mail?: boolean
  rate_limit: string
  editable: boolean
  vars: NotifyVar[] | null
  sample: Record<string, string> | null
  override: NotifyOverride
  default_subject: string
  default_body: string
  stats: NotifyStats
  /** 这类通知允许走哪些通道（一个都不勾 = 整类停发） */
  allowed_channels?: string[]
}

type NotifyChannelStat = { enabled: number; configured: number }

type NotifyChannelEntry = {
  key: string
  locked: boolean
  enabled: boolean
  stats: NotifyChannelStat
}

type NotifyEmailShell = {
  enabled: boolean
  accent?: string
  logo_url?: string
  header?: string
  footer?: string
}

type NotifyDeliveryFailure = {
  at: number
  type: string
  channel: string
  reason: string
}

type NotifyCatalog = {
  types: NotifyTypeEntry[]
  recent_failures?: NotifyDeliveryFailure[]
  email_configured: boolean
  email_provider: string
  channels: NotifyChannelEntry[]
  matrix_stats: Record<string, Record<string, number>>
  email_shell: NotifyEmailShell
}

/** 通道 key → 界面文案（与个人设置的叫法保持一致）。 */
const CHANNEL_LABEL_KEYS: Record<string, string> = {
  web: 'In-app',
  email: 'Email',
  webhook: 'Webhook',
  bark: 'Bark',
  gotify: 'Gotify',
}

const CHANNEL_ORDER = ['web', 'email', 'webhook', 'bark', 'gotify']

/** 邮件外壳主色预设：几个适配浅底白卡的常用色，点到即用。 */
const SHELL_PRESET_COLORS = [
  '#2563eb',
  '#4f46e5',
  '#0d9488',
  '#ea580c',
  '#db2777',
  '#111827',
]

type NotifyCatalogResponse = {
  success: boolean
  message: string
  data: NotifyCatalog
}

const CATALOG_KEY = ['notify-catalog'] as const

/**
 * 邮件外壳：逐字对照后端 setting/notification_setting/email_shell.go 的
 * ApplyEmailShell（table 版式、主色、可选页头、以主题作标题、默认页脚、
 * 正文按空行分段）。预览必须长得和真发出去的一样，改后端版式时请同步这里。
 */
function renderEmailBody(content: string): string {
  if (/<[a-z][\s\S]*>/i.test(content)) return content
  const paragraphs = content.replace(/\r\n/g, '\n').split('\n\n')
  const parts: string[] = []
  for (const raw of paragraphs) {
    const paragraph = raw.trim()
    if (!paragraph) continue
    parts.push(
      `<p style="margin:0 0 14px 0">${paragraph.replace(/\n/g, '<br>')}</p>`
    )
  }
  return parts.length > 0 ? parts.join('') : content
}

// 与后端 ApplyEmailShell 同口径：属性值转义，预览才和真信一致。
function escapeHtmlAttribute(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

function wrapEmailShell(
  subject: string,
  content: string,
  shell: Pick<NotifyEmailShell, 'enabled' | 'accent' | 'logo_url' | 'header' | 'footer'>,
  siteName: string
): string {
  if (!shell.enabled || !content.trim()) return content
  const accent = /^#[0-9a-f]{3,8}$/i.test((shell.accent ?? '').trim())
    ? (shell.accent ?? '').trim()
    : '#2563eb'
  const footer =
    (shell.footer ?? '').trim() ||
    `本邮件由 ${siteName} 自动发送，请勿直接回复。`
  const font =
    "-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,sans-serif"
  const header = (shell.header ?? '').trim()
  const logo = (shell.logo_url ?? '').trim()
  const headerRow =
    header || logo
      ? `<tr><td style="padding:24px 26px 0 26px">${
          logo
            ? `<img src="${escapeHtmlAttribute(logo)}" alt="" height="28" style="display:block;border:0;height:28px;width:auto;margin:0 0 10px 0">`
            : ''
        }${
          header
            ? `<div style="font-family:${font};font-size:13px;line-height:1.5;color:#6b7280">${header}</div>`
            : ''
        }</td></tr>`
      : ''
  const title = subject.trim()
  const titleRow = title
    ? `<tr><td style="padding:${headerRow ? '10px' : '22px'} 26px 4px;font-family:${font};font-size:18px;font-weight:600;line-height:1.4;letter-spacing:-0.01em;color:#0f172a">${title}</td></tr>`
    : headerRow
      ? ''
      : `<tr><td style="height:22px;line-height:22px;font-size:0">&nbsp;</td></tr>`
  const body = renderEmailBody(content)
  return (
    `<div style="margin:0;padding:0;background:#f4f5f7">` +
    `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f4f5f7">` +
    `<tr><td align="center" style="padding:28px 12px">` +
    `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" ` +
    `style="max-width:560px;width:100%;background:#ffffff;border:1px solid #e8eaee;border-radius:16px;overflow:hidden">` +
    `<tr><td height="4" style="height:4px;line-height:4px;font-size:0;background:${accent}">&nbsp;</td></tr>${
      headerRow
    }${
      titleRow
    }<tr><td style="padding:8px 26px 26px 26px;font-family:${font};font-size:15px;line-height:1.75;color:#1f2937">${body}</td></tr>` +
    `<tr><td style="padding:16px 26px;border-top:1px solid #eef0f3;font-family:${font};font-size:12px;line-height:1.65;color:#6b7280">${footer}</td></tr>` +
    `</table></td></tr></table></div>`
  )
}

/** 把 {{name}} 替换成样例值，预览和真实渲染用同一套占位符语义。 */
function renderSample(text: string, entry: NotifyTypeEntry): string {
  return text.replace(
    /\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g,
    (match, name: string) => {
      const key = name.toLowerCase()
      if (key === 'site') return 'Muu AstableAPI'
      if (key === 'value') return entry.sample?.value ?? ''
      return entry.sample?.[key] ?? match
    }
  )
}

function hasOverride(override: NotifyOverride): boolean {
  return Boolean(
    override.disabled ||
    (override.subject ?? '').trim() ||
    (override.body ?? '').trim()
  )
}

function formatLastSent(value: number, never: string): string {
  if (!value) return never
  const date = new Date(value * 1000)
  return date.toLocaleString()
}

export function NotificationSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [activeType, setActiveType] = useState<string | null>(null)
  const [channelUsers, setChannelUsers] = useState<string | null>(null)
  const [shellOpen, setShellOpen] = useState(false)
  const [accountsOpen, setAccountsOpen] = useState(false)

  const { data, isLoading } = useQuery({
    queryKey: CATALOG_KEY,
    queryFn: async () => {
      const response = await api.get<NotifyCatalogResponse>(
        '/api/option/notifications'
      )
      return response.data.data
    },
  })

  const saveTemplate = useMutation({
    mutationFn: async (payload: {
      type: string
      disabled: boolean
      subject: string
      body: string
      channels?: string[]
    }) => {
      await api.put('/api/option/notifications', payload)
    },
    onSuccess: () => {
      toast.success(t('Saved successfully'))
      queryClient.invalidateQueries({ queryKey: CATALOG_KEY })
      setActiveType(null)
    },
    onError: (error: unknown) => {
      const message =
        (error as { response?: { data?: { message?: string } } })?.response
          ?.data?.message ?? t('Save failed')
      toast.error(message)
    },
  })

  const toggleChannel = useMutation({
    mutationFn: async (channels: Record<string, boolean>) => {
      await api.put('/api/option/notification_channels', { channels })
    },
    onSuccess: () => {
      toast.success(t('Saved successfully'))
      queryClient.invalidateQueries({ queryKey: CATALOG_KEY })
    },
    onError: (error: unknown) => {
      const message =
        (error as { response?: { data?: { message?: string } } })?.response
          ?.data?.message ?? t('Save failed')
      toast.error(message)
    },
  })

  const saveShell = useMutation({
    mutationFn: async (payload: NotifyEmailShell) => {
      await api.put('/api/option/notification_email_shell', payload)
    },
    onSuccess: () => {
      toast.success(t('Saved successfully'))
      queryClient.invalidateQueries({ queryKey: CATALOG_KEY })
      setShellOpen(false)
    },
    onError: (error: unknown) => {
      const message =
        (error as { response?: { data?: { message?: string } } })?.response
          ?.data?.message ?? t('Save failed')
      toast.error(message)
    },
  })

  // 目录是稳定引用，否则下面那个 useMemo 每次渲染都会重算
  const entries = useMemo(() => data?.types ?? [], [data?.types])
  const active = useMemo(
    () => entries.find((entry) => entry.type === activeType) ?? null,
    [entries, activeType]
  )

  return (
    <SettingsSection title={t('Notifications')}>
      <div className='flex min-w-0 flex-col gap-3'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <p className='text-muted-foreground max-w-3xl text-sm'>
            {t(
              'Every notification the site can send, who receives it and when it fires. Empty templates fall back to the built-in copy.'
            )}
          </p>
          <Button
            variant='outline'
            size='sm'
            className='shrink-0'
            onClick={() => setShellOpen(true)}
          >
            {t('Email layout')}
            <span className='text-muted-foreground text-xs'>
              {data?.email_shell.enabled ? t('Enabled') : t('Off')}
            </span>
          </Button>
        </div>

        {data && data.recent_failures && data.recent_failures.length > 0 ? (
          <div className='border-destructive/40 rounded-md border px-3 py-2'>
            <div className='text-sm font-medium'>
              {t('Recent delivery failures')}
            </div>
            <ul className='mt-1 flex flex-col gap-1 text-xs'>
              {data.recent_failures.slice(0, 5).map((failure, index) => (
                <li
                  key={`${failure.at}-${index}`}
                  className='text-muted-foreground break-all'
                >
                  {new Date(failure.at * 1000).toLocaleString()} ·{' '}
                  {failure.type || t('System mail')} / {failure.channel} ·{' '}
                  {failure.reason}
                </li>
              ))}
            </ul>
          </div>
        ) : null}

        <div className='pt-1 text-sm font-medium'>
          {t('Notification channels')}
        </div>

        {data ? (
          <div className='grid gap-2 sm:grid-cols-2 lg:grid-cols-3'>
            {CHANNEL_ORDER.map((key) => {
              const channel = data.channels.find((item) => item.key === key)
              if (!channel) return null
              return (
                <div
                  key={key}
                  className='flex items-center justify-between gap-2 rounded-md border px-3 py-2'
                >
                  <div className='min-w-0'>
                    <div className='flex items-center gap-1.5 text-sm font-medium'>
                      {t(CHANNEL_LABEL_KEYS[key])}
                      {channel.locked ? (
                        <Badge variant='outline'>
                          {t('Users cannot turn it off')}
                        </Badge>
                      ) : null}
                      {key === 'email' && !data.email_configured ? (
                        <Badge variant='warning'>
                          {t('Mail not configured')}
                        </Badge>
                      ) : null}
                    </div>
                    <div className='text-muted-foreground text-xs'>
                      {t('{{count}} users enabled', {
                        count: channel.stats.enabled,
                      })}
                      {' · '}
                      {t('{{count}} ready to receive', {
                        count: channel.stats.configured,
                      })}
                    </div>
                  </div>
                  <div className='flex shrink-0 items-center gap-2'>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => setChannelUsers(key)}
                    >
                      {t('View users')}
                    </Button>
                    <Switch
                      checked={channel.enabled}
                      onCheckedChange={(checked) =>
                        toggleChannel.mutate({
                          // 后端只持久化「被关掉」的那些，必须整表提交，
                          // 否则把某条通道重新打开时，别的关着的通道会被一起放回来
                          ...Object.fromEntries(
                            (data.channels ?? []).map((item) => [
                              item.key,
                              item.enabled,
                            ])
                          ),
                          [key]: checked,
                        })
                      }
                    />
                  </div>
                </div>
              )
            })}
          </div>
        ) : null}
        {data && !data.email_configured ? (
          <div className='rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-700 dark:text-amber-400'>
            {t(
              'The email channel is not configured yet, so mail notifications cannot be delivered.'
            )}
          </div>
        ) : null}

        <div className='flex items-center gap-2 pt-1 text-sm font-medium'>
          {t('Notification types')}
          {entries.length > 0 ? (
            <span className='text-muted-foreground text-xs font-normal'>
              {entries.length}
            </span>
          ) : null}
        </div>

        <div className='flex flex-col gap-2'>
          {isLoading ? (
            <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
          ) : (
            entries.map((entry) => {
              const allowed = entry.allowed_channels ?? CHANNEL_ORDER
              let channelText = allowed
                .map((key) => t(CHANNEL_LABEL_KEYS[key] ?? key))
                .join(' + ')
              if (allowed.length === 0) {
                channelText = t('Disabled')
              } else if (CHANNEL_ORDER.every((key) => allowed.includes(key))) {
                channelText = t('All {{count}} channels', {
                  count: allowed.length,
                })
              }
              const counted = CHANNEL_ORDER.filter(
                (key) => (data?.matrix_stats?.[entry.type]?.[key] ?? 0) > 0
              )

              return (
                <div
                  key={entry.type}
                  role='button'
                  tabIndex={0}
                  onClick={() => setActiveType(entry.type)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault()
                      setActiveType(entry.type)
                    }
                  }}
                  className='hover:bg-muted/40 focus-visible:ring-ring/50 flex w-full min-w-0 cursor-pointer flex-col gap-1.5 rounded-md border px-3 py-2 text-left transition focus-visible:ring-[3px] focus-visible:outline-none'
                >
                  <div className='flex min-w-0 flex-wrap items-center gap-2'>
                    <span className='text-sm font-medium'>{entry.title}</span>
                    {entry.audience === 'admin' ? (
                      <Badge variant='outline'>{t('Admin')}</Badge>
                    ) : (
                      <Badge variant='outline'>{t('User')}</Badge>
                    )}
                    {entry.override.disabled ? (
                      <Badge variant='destructive'>{t('Disabled')}</Badge>
                    ) : null}
                    {hasOverride(entry.override) && !entry.override.disabled ? (
                      <Badge variant='secondary'>{t('Customized')}</Badge>
                    ) : null}
                    {!entry.editable ? (
                      <Badge variant='outline'>{t('System template')}</Badge>
                    ) : null}
                  </div>

                  <p className='text-muted-foreground min-w-0 text-xs'>
                    {entry.trigger}
                  </p>

                  <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 border-t pt-2'>
                    <NotifyFact
                      label={t('Recipients')}
                      value={entry.recipients}
                      wrap
                    />
                    <NotifyFact label={t('Channels')} value={channelText} />
                    <NotifyFact
                      label={t('Last sent')}
                      value={formatLastSent(
                        entry.stats.last_at,
                        t('Never sent')
                      )}
                    />
                    <NotifyFact
                      label={t('In-app count')}
                      value={entry.stats.total}
                    />
                    {counted.length > 0 ? (
                      <div className='ms-auto flex shrink-0 items-center gap-1'>
                        {counted.map((key) => (
                          <span
                            key={key}
                            className='bg-muted text-muted-foreground rounded px-1.5 py-0.5 text-[11px] whitespace-nowrap'
                            title={t(CHANNEL_LABEL_KEYS[key])}
                          >
                            {t(CHANNEL_LABEL_KEYS[key])}{' '}
                            {data?.matrix_stats?.[entry.type]?.[key]}
                          </span>
                        ))}
                      </div>
                    ) : null}
                  </div>
                </div>
              )
            })
          )}
        </div>
      </div>

      <div className='border-border/70 flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2'>
        <div className='min-w-0'>
          <div className='text-sm font-medium'>{t('By user')}</div>
          <p className='text-muted-foreground text-xs'>
            {t('Search users and send a notice to the people you select.')}
          </p>
        </div>
        <Button
          variant='outline'
          size='sm'
          className='h-8'
          onClick={() => setAccountsOpen(true)}
        >
          <Users className='me-1 size-3.5' />
          {t('Search and send')}
        </Button>
      </div>

      <NotifyAccountsDialog
        open={accountsOpen}
        onOpenChange={setAccountsOpen}
      />

      <ChannelUsersDialog
        channel={channelUsers}
        onClose={() => setChannelUsers(null)}
      />

      <Dialog open={shellOpen} onOpenChange={setShellOpen}>
        <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-2xl'>
          {data ? (
            <EmailShellEditor
              shell={data.email_shell}
              saving={saveShell.isPending}
              onSave={(payload) => saveShell.mutate(payload)}
            />
          ) : null}
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(active)}
        onOpenChange={(open) => !open && setActiveType(null)}
      >
        <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-3xl'>
          {active ? (
            <NotifyEditor
              entry={active}
              shell={data?.email_shell ?? { enabled: false }}
              saving={saveTemplate.isPending}
              onSave={(payload) =>
                saveTemplate.mutate({ type: active.type, ...payload })
              }
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </SettingsSection>
  )
}

type NotifyEditorProps = {
  entry: NotifyTypeEntry
  shell: NotifyEmailShell
  saving: boolean
  onSave: (payload: {
    disabled: boolean
    subject: string
    body: string
    channels: string[]
  }) => void
}

function NotifyEditor({ entry, shell, saving, onSave }: NotifyEditorProps) {
  const { t } = useTranslation()
  // 外壳页脚默认文案里带站点名，预览要用真实站点名
  const { status } = useStatus()
  const systemName = String(status?.systemName ?? '')
  const [disabled, setDisabled] = useState(Boolean(entry.override.disabled))
  // 站点给这类通知挑的通道；一个都不勾等于整类停发（与旧的「停用」同义）
  const [channels, setChannels] = useState<string[]>(
    entry.allowed_channels ?? CHANNEL_ORDER
  )
  const [subject, setSubject] = useState(entry.override.subject ?? '')
  const [body, setBody] = useState(entry.override.body ?? '')

  const resetToDefault = () => {
    setDisabled(false)
    setChannels(CHANNEL_ORDER)
    setSubject('')
    setBody('')
    onSave({
      disabled: false,
      subject: '',
      body: '',
      channels: CHANNEL_ORDER,
    })
  }

  const [testing, setTesting] = useState(false)
  const sendTestEmail = async (type: string) => {
    setTesting(true)
    try {
      await api.post('/api/option/notifications/test', { type })
      toast.success(t('Test email sent'))
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setTesting(false)
    }
  }

  const previewSubject = renderSample(
    subject.trim() || entry.default_subject,
    entry
  )
  const previewBody = renderSample(body.trim() || entry.default_body, entry)
  const plainBodyHtml = previewBody
    .replace(/<br\s*\/?>/gi, '\n')
    .split('\n')
    .map((line) => `<p>${line}</p>`)
    .join('')
  // 会走邮件的通知真的套上全局外壳再发出，预览也套上，否则「看到的样子」和
  // 「收到的样子」不一致；能不能走邮件由后端在目录里标注（mail）而不是看前缀
  const previewHtml =
    (entry.mail ?? entry.type.startsWith('mail_'))
      ? wrapEmailShell(previewSubject, previewBody, shell, systemName)
      : `<style>body{font:13px/1.6 system-ui;margin:0}p{margin:0 0 8px}</style>${plainBodyHtml}`

  return (
    <>
      <DialogHeader>
        <DialogTitle>{entry.title}</DialogTitle>
        <DialogDescription>{entry.trigger}</DialogDescription>
      </DialogHeader>

      <div className='grid gap-3 text-sm sm:grid-cols-2'>
        <Info label={t('Recipients')} value={entry.recipients} />
        <Info label={t('Channels')} value={entry.channels.join(' · ')} />
        <Info label={t('Frequency limit')} value={entry.rate_limit} />
        <Info
          label={t('Last sent')}
          value={formatLastSent(entry.stats.last_at, t('Never sent'))}
        />
      </div>

      {!entry.editable ? (
        <div className='rounded-md border px-3 py-2 text-sm'>
          {t('This template is generated by the system and cannot be edited.')}
          <pre className='text-muted-foreground mt-2 text-xs whitespace-pre-wrap'>
            {entry.default_body}
          </pre>
        </div>
      ) : (
        <div className='flex flex-col gap-4'>
          {entry.type.startsWith('mail_') ? (
            <p className='text-muted-foreground rounded-md border px-3 py-2 text-xs'>
              {t(
                'Verification, password reset, binding and security mails are transactional: they always send and cannot be turned off.'
              )}
            </p>
          ) : (
            <div className='space-y-2 rounded-md border px-3 py-2'>
              <div>
                <div className='text-sm font-medium'>
                  {t('This notification goes to')}
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Pick the channels this type may use. Clearing all of them stops the notification site-wide, in-app messages included.'
                  )}
                </p>
              </div>
              <div className='flex flex-wrap gap-3'>
                {CHANNEL_ORDER.map((key) => {
                  const checked = channels.includes(key)
                  return (
                    <label
                      key={key}
                      className='flex cursor-pointer items-center gap-2 text-sm'
                    >
                      <Checkbox
                        checked={checked}
                        onCheckedChange={(next) => {
                          const enabled = Boolean(next)
                          setChannels((current) =>
                            enabled
                              ? CHANNEL_ORDER.filter(
                                  (item) =>
                                    item === key || current.includes(item)
                                )
                              : current.filter((item) => item !== key)
                          )
                          // 任一通道被勾上就该恢复发送；全不勾由后端标成停用
                          if (enabled) setDisabled(false)
                        }}
                      />
                      {t(CHANNEL_LABEL_KEYS[key])}
                    </label>
                  )
                })}
              </div>
              {channels.length === 0 ? (
                <p className='text-destructive text-xs'>
                  {t(
                    'No channel selected: this notification will not be sent.'
                  )}
                </p>
              ) : null}
            </div>
          )}

          {entry.vars && entry.vars.length > 0 ? (
            <div className='flex flex-col gap-1'>
              <span className='text-sm font-medium'>{t('Placeholders')}</span>
              <div className='flex flex-wrap gap-2 text-xs'>
                {entry.vars.map((variable) => (
                  <span
                    key={variable.name}
                    className='bg-muted rounded px-2 py-1 font-mono'
                    title={variable.label}
                  >
                    {`{{${variable.name}}}`}
                  </span>
                ))}
                <span className='bg-muted rounded px-2 py-1 font-mono'>
                  {'{{site}}'}
                </span>
              </div>
            </div>
          ) : null}

          <div className='flex flex-col gap-2'>
            <Label htmlFor='notify-subject'>{t('Subject')}</Label>
            <Input
              id='notify-subject'
              value={subject}
              placeholder={entry.default_subject}
              onChange={(event) => setSubject(event.target.value)}
            />
          </div>

          <div className='flex flex-col gap-2'>
            <Label htmlFor='notify-body'>{t('Body')}</Label>
            <Textarea
              id='notify-body'
              value={body}
              placeholder={entry.default_body}
              className='min-h-40 font-mono text-xs'
              onChange={(event) => setBody(event.target.value)}
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'Only fields you fill in replace the built-in copy; leave them empty to keep the default.'
              )}
            </p>
          </div>

          <div className='flex flex-col gap-2'>
            <Label>{t('Preview')}</Label>
            <div className='bg-background rounded-md border p-3'>
              <div className='mb-2 text-sm font-semibold'>{previewSubject}</div>
              <iframe
                title='notify-preview'
                sandbox=''
                className='h-40 w-full'
                srcDoc={previewHtml}
              />
            </div>
          </div>
        </div>
      )}

      <DialogFooter>
        {entry.type.startsWith('mail_') ? (
          <Button
            variant='outline'
            className='mr-auto'
            disabled={testing}
            onClick={() => void sendTestEmail(entry.type)}
          >
            {t('Send test email')}
          </Button>
        ) : null}
        {entry.editable ? (
          <Button variant='ghost' onClick={resetToDefault}>
            {t('Reset to default')}
          </Button>
        ) : null}
        <Button
          data-testid='notify-template-save'
          disabled={!entry.editable || saving}
          onClick={() =>
            onSave({
              // 一个通道都不勾 = 整类停发
              disabled: disabled || channels.length === 0,
              subject,
              body,
              channels,
            })
          }
        >
          {t('Save')}
        </Button>
      </DialogFooter>
    </>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className='flex flex-col gap-0.5'>
      <span className='text-muted-foreground text-xs'>{label}</span>
      <span>{value}</span>
    </div>
  )
}

type NotifyChannelUser = {
  id: number
  username: string
  display_name: string
  email: string
  role: number
  configured: boolean
}

type ChannelUsersResponse = {
  success: boolean
  data: {
    total: number
    page: number
    size: number
    items: NotifyChannelUser[]
  }
}

/** 某个通道的用户名单：管理员要能回答「这条通道开了几个人、是哪些人」。 */
function ChannelUsersDialog({
  channel,
  onClose,
}: {
  channel: string | null
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const size = 20

  const { data, isFetching } = useQuery({
    queryKey: ['notify-channel-users', channel, keyword, page],
    enabled: Boolean(channel),
    queryFn: async () => {
      const response = await api.get<ChannelUsersResponse>(
        '/api/option/notification_users',
        {
          params: { channel, keyword, page, size },
        }
      )
      return response.data.data
    },
  })

  const items = data?.items ?? []
  const total = data?.total ?? 0
  const maxPage = Math.max(1, Math.ceil(total / size))

  return (
    <Dialog open={Boolean(channel)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>
            {t('{{channel}} users', {
              channel: channel ? t(CHANNEL_LABEL_KEYS[channel] ?? channel) : '',
            })}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Users whose settings include this channel. Grey rows have no address configured yet.'
            )}
          </DialogDescription>
        </DialogHeader>

        <Input
          value={keyword}
          placeholder={t('Search username or email')}
          onChange={(event) => {
            setKeyword(event.target.value)
            setPage(1)
          }}
        />

        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('User')}</TableHead>
              <TableHead>{t('Email')}</TableHead>
              <TableHead className='text-right'>{t('Status')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isFetching && items.length === 0 ? (
              <TableRow>
                <TableCell colSpan={3} className='text-muted-foreground'>
                  {t('Loading...')}
                </TableCell>
              </TableRow>
            ) : items.length === 0 ? (
              <TableRow>
                <TableCell colSpan={3} className='text-muted-foreground'>
                  {t('No users yet')}
                </TableCell>
              </TableRow>
            ) : (
              items.map((user) => (
                <TableRow key={user.id}>
                  <TableCell>
                    <div className='text-sm'>
                      {user.display_name || user.username}
                    </div>
                    <div className='text-muted-foreground text-xs'>
                      #{user.id} {user.username}
                    </div>
                  </TableCell>
                  <TableCell className='text-sm'>{user.email || '—'}</TableCell>
                  <TableCell className='text-right text-xs'>
                    {user.configured ? (
                      <Badge variant='secondary'>{t('Ready')}</Badge>
                    ) : (
                      <Badge variant='outline'>{t('Not configured')}</Badge>
                    )}
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>

        <DialogFooter className='items-center justify-between sm:justify-between'>
          <span className='text-muted-foreground text-xs'>
            {t('{{total}} users in total', { total })}
          </span>
          <div className='flex items-center gap-2'>
            <Button
              variant='ghost'
              size='sm'
              disabled={page <= 1}
              onClick={() => setPage((current) => Math.max(1, current - 1))}
            >
              {t('Previous')}
            </Button>
            <span className='text-xs'>
              {page} / {maxPage}
            </span>
            <Button
              variant='ghost'
              size='sm'
              disabled={page >= maxPage}
              onClick={() => setPage((current) => current + 1)}
            >
              {t('Next')}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 邮件全局外壳：所有出站邮件共用的页头、页脚与主色。 */
function EmailShellEditor({
  shell,
  saving,
  onSave,
}: {
  shell: NotifyEmailShell
  saving: boolean
  onSave: (payload: NotifyEmailShell) => void
}) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const systemName = String(status?.systemName ?? '')
  const [enabled, setEnabled] = useState(Boolean(shell.enabled))
  const [accent, setAccent] = useState(shell.accent ?? '#2563eb')
  const [logo, setLogo] = useState(shell.logo_url ?? '')
  const [header, setHeader] = useState(shell.header ?? '')
  const [footer, setFooter] = useState(shell.footer ?? '')

  const sampleBody =
    '<p>你好，这是一封示例通知的正文。</p><p>正文里的链接、按钮与列表都会保留原样。</p>'
  const previewHtml = wrapEmailShell(
    t('Notification'),
    sampleBody,
    { enabled: true, accent, logo_url: logo, header, footer },
    systemName
  )

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('Email layout')}</DialogTitle>
        <DialogDescription>
          {t(
            'Shared by every outgoing email: verification codes, alerts and notifications. Per-type text is edited on each row.'
          )}
        </DialogDescription>
      </DialogHeader>

      <div className='flex flex-col gap-4'>
        <div className='flex items-center justify-between rounded-md border px-3 py-2'>
          <div>
            <div className='text-sm font-medium'>
              {t('Use the global layout')}
            </div>
            <p className='text-muted-foreground text-xs'>
              {t('Turned off, emails keep the plain body exactly as before.')}
            </p>
          </div>
          <Switch checked={enabled} onCheckedChange={setEnabled} />
        </div>

        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='flex flex-col gap-2'>
            <Label htmlFor='shell-accent'>{t('Accent color')}</Label>
            <div className='flex items-center gap-2'>
              <span
                aria-hidden='true'
                className='h-9 w-12 shrink-0 rounded border'
                style={{ backgroundColor: accent }}
              />
              <Input
                id='shell-accent'
                value={accent}
                onChange={(event) => setAccent(event.target.value)}
              />
            </div>
            <div className='flex flex-wrap gap-1.5'>
              {SHELL_PRESET_COLORS.map((color) => (
                <button
                  key={color}
                  type='button'
                  aria-label={color}
                  title={color}
                  onClick={() => setAccent(color)}
                  style={{ backgroundColor: color }}
                  className={
                    accent.toLowerCase() === color
                      ? 'ring-ring ring-offset-background h-6 w-6 rounded-full ring-2 ring-offset-2'
                      : 'h-6 w-6 rounded-full opacity-80 transition hover:opacity-100'
                  }
                />
              ))}
            </div>
          </div>
          <div className='flex flex-col gap-2'>
            <Label htmlFor='shell-header'>{t('Header')}</Label>
            <Input
              id='shell-header'
              value={header}
              placeholder={t('Site name')}
              onChange={(event) => setHeader(event.target.value)}
            />
          </div>
        </div>

        <div className='flex flex-col gap-2'>
          <Label htmlFor='shell-logo'>{t('Logo URL')}</Label>
          <Input
            id='shell-logo'
            value={logo}
            placeholder='https://example.com/logo.png'
            onChange={(event) => setLogo(event.target.value)}
          />
          <p className='text-muted-foreground text-xs'>
            {t('Optional; shown at the top of every email.')}
          </p>
        </div>

        <div className='flex flex-col gap-2'>
          <Label htmlFor='shell-footer'>{t('Footer')}</Label>
          <Textarea
            id='shell-footer'
            value={footer}
            placeholder={t('Sent automatically, please do not reply.')}
            className='min-h-20 text-xs'
            onChange={(event) => setFooter(event.target.value)}
          />
        </div>

        <div className='flex flex-col gap-2'>
          <Label>{t('Preview')}</Label>
          <iframe
            title='email-shell-preview'
            sandbox=''
            className='h-56 w-full rounded border'
            srcDoc={previewHtml}
          />
        </div>
      </div>

      <DialogFooter>
        <Button
          disabled={saving}
          onClick={() =>
            onSave({ enabled, accent, logo_url: logo, header, footer })
          }
        >
          {t('Save')}
        </Button>
      </DialogFooter>
    </>
  )
}
