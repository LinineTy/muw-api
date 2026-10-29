// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
import { api } from '@/lib/api'

import { SettingsSection } from '../components/settings-section'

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
  rate_limit: string
  editable: boolean
  vars: NotifyVar[] | null
  sample: Record<string, string> | null
  override: NotifyOverride
  default_subject: string
  default_body: string
  stats: NotifyStats
}

type NotifyCatalog = {
  types: NotifyTypeEntry[]
  email_configured: boolean
  email_provider: string
}

type NotifyCatalogResponse = {
  success: boolean
  message: string
  data: NotifyCatalog
}

const CATALOG_KEY = ['notify-catalog'] as const

/** 把 {{name}} 替换成样例值，预览和真实渲染用同一套占位符语义。 */
function renderSample(text: string, entry: NotifyTypeEntry): string {
  return text.replace(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g, (match, name: string) => {
    const key = name.toLowerCase()
    if (key === 'site') return 'Muu AstableAPI'
    if (key === 'value') return entry.sample?.value ?? ''
    return entry.sample?.[key] ?? match
  })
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

  const entries = data?.types ?? []
  const active = useMemo(
    () => entries.find((entry) => entry.type === activeType) ?? null,
    [entries, activeType]
  )

  return (
    <SettingsSection title={t('Notifications')}>
      <div className='flex flex-col gap-3'>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Every notification the site can send, who receives it and when it fires. Empty templates fall back to the built-in copy.'
          )}
        </p>
        {data && !data.email_configured ? (
          <div className='rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-700 dark:text-amber-400'>
            {t(
              'The email channel is not configured yet, so mail notifications cannot be delivered.'
            )}
          </div>
        ) : null}

        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Notification Types')}</TableHead>
              <TableHead>{t('Recipients')}</TableHead>
              <TableHead>{t('Last sent')}</TableHead>
              <TableHead className='text-right'>{t('Channels')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading ? (
              <TableRow>
                <TableCell colSpan={4} className='text-muted-foreground'>
                  {t('Loading...')}
                </TableCell>
              </TableRow>
            ) : (
              entries.map((entry) => (
                <TableRow
                  key={entry.type}
                  className='cursor-pointer'
                  onClick={() => setActiveType(entry.type)}
                >
                  <TableCell>
                    <div className='flex flex-wrap items-center gap-2'>
                      <span className='font-medium'>{entry.title}</span>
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
                        <Badge variant='outline'>
                          {t('System template')}
                        </Badge>
                      ) : null}
                    </div>
                    <p className='text-muted-foreground mt-1 max-w-xl text-xs'>
                      {entry.trigger}
                    </p>
                  </TableCell>
                  <TableCell className='align-top text-sm'>
                    {entry.recipients}
                  </TableCell>
                  <TableCell className='align-top text-sm'>
                    <div>{formatLastSent(entry.stats.last_at, t('Never sent'))}</div>
                    <div className='text-muted-foreground text-xs'>
                      {t('In-app messages')}: {entry.stats.total}
                    </div>
                  </TableCell>
                  <TableCell className='align-top text-right text-xs'>
                    {entry.channels.join(' · ')}
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>

      <Dialog open={Boolean(active)} onOpenChange={(open) => !open && setActiveType(null)}>
        <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-3xl'>
          {active ? (
            <NotifyEditor
              entry={active}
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
  saving: boolean
  onSave: (payload: {
    disabled: boolean
    subject: string
    body: string
  }) => void
}

function NotifyEditor({ entry, saving, onSave }: NotifyEditorProps) {
  const { t } = useTranslation()
  const [disabled, setDisabled] = useState(Boolean(entry.override.disabled))
  const [subject, setSubject] = useState(entry.override.subject ?? '')
  const [body, setBody] = useState(entry.override.body ?? '')

  const resetToDefault = () => {
    setDisabled(false)
    setSubject('')
    setBody('')
    onSave({ disabled: false, subject: '', body: '' })
  }

  const previewSubject = renderSample(subject.trim() || entry.default_subject, entry)
  const previewBody = renderSample(body.trim() || entry.default_body, entry)
  const previewHtml = previewBody
    .replace(/<br\s*\/?>/gi, '\n')
    .split('\n')
    .map((line) => `<p>${line}</p>`)
    .join('')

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
          <pre className='text-muted-foreground mt-2 whitespace-pre-wrap text-xs'>
            {entry.default_body}
          </pre>
        </div>
      ) : (
        <div className='flex flex-col gap-4'>
          <div className='flex items-center justify-between rounded-md border px-3 py-2'>
            <div>
              <div className='text-sm font-medium'>
                {t('Send this notification')}
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Turning this off stops the notification site-wide, including in-app messages.'
                )}
              </p>
            </div>
            <Switch
              checked={!disabled}
              onCheckedChange={(checked) => setDisabled(!checked)}
            />
          </div>

          {entry.vars && entry.vars.length > 0 ? (
            <div className='flex flex-col gap-1'>
              <span className='text-sm font-medium'>{t('Placeholders')}</span>
              <div className='flex flex-wrap gap-2 text-xs'>
                {entry.vars.map((variable) => (
                  <span
                    key={variable.name}
                    className='rounded bg-muted px-2 py-1 font-mono'
                    title={variable.label}
                  >
                    {`{{${variable.name}}}`}
                  </span>
                ))}
                <span className='rounded bg-muted px-2 py-1 font-mono'>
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
            <div className='rounded-md border bg-background p-3'>
              <div className='mb-2 text-sm font-semibold'>{previewSubject}</div>
              <iframe
                title='notify-preview'
                sandbox=''
                className='h-40 w-full'
                srcDoc={`<style>body{font:13px/1.6 system-ui;margin:0}p{margin:0 0 8px}</style>${previewHtml}`}
              />
            </div>
          </div>
        </div>
      )}

      <DialogFooter>
        {entry.editable ? (
          <Button variant='ghost' onClick={resetToDefault}>
            {t('Reset to default')}
          </Button>
        ) : null}
        <Button
          data-testid='notify-template-save'
          disabled={!entry.editable || saving}
          onClick={() => onSave({ disabled, subject, body })}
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
