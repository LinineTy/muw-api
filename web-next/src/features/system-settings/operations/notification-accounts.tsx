// @muw-owned
// 「按用户」的通知配置视图：一行一个用户，带全部通道状态，支持按配置情况筛选，
// 并可直接对选中用户投递自定义通知（站内消息 / 邮件，二次确认）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronLeft, ChevronRight, Search, Send } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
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

const CHANNELS = ['email', 'webhook', 'bark', 'gotify'] as const

type ChannelKey = (typeof CHANNELS)[number]

type AccountChannel = { configured: boolean; detail: string }

type AccountRow = {
  id: number
  username: string
  display_name: string
  activated: boolean
  role: number
  channels: Record<string, AccountChannel>
}

type AccountsResponse = {
  total: number
  items: AccountRow[]
  summary: {
    total: number
    activated: number
    unactivated: number
    email_ready: number
    email_missing: number
    any_ready: number
    none_ready: number
  }
}

type DeliverSkipped = {
  user_id: number
  username: string
  reason: string
}

type DeliverResponse = {
  requested: number
  delivered: number
  web: number
  email: number
  web_failed?: number
  email_failed?: number
  skipped_total: number
  skipped?: DeliverSkipped[]
}

const ACCOUNTS_KEY = ['notify-accounts'] as const

export function NotifyAccountsDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [page, setPage] = useState(1)
  const [size] = useState(20)
  const [keyword, setKeyword] = useState('')
  const [appliedKeyword, setAppliedKeyword] = useState('')
  const [activated, setActivated] = useState('1')
  const [channel, setChannel] = useState('all')
  const [configured, setConfigured] = useState('all')
  const [selected, setSelected] = useState<Map<number, string>>(new Map())
  const [composeOpen, setComposeOpen] = useState(false)
  // Base UI 的 Select 只有拿到 items 才会把 value 渲染成文案，否则显示原始值（1 / all）。
  const activatedOptions = useMemo(
    () => [
      { value: '1', label: t('Activated') },
      { value: '0', label: t('Unactivated') },
      { value: 'all', label: t('All') },
    ],
    [t]
  )
  const configuredOptions = useMemo(
    () => [
      { value: 'all', label: t('All') },
      { value: 'yes', label: t('Configured') },
      { value: 'no', label: t('Not configured') },
    ],
    [t]
  )
  const channelOptions = useMemo(
    () => [
      { value: 'all', label: t('Any channel') },
      ...CHANNELS.map((key) => ({
        value: key,
        label: t(CHANNEL_LABEL_KEYS[key]),
      })),
    ],
    [t]
  )

  const params = useMemo(
    () => ({
      page,
      size,
      keyword: appliedKeyword,
      activated,
      channel: channel === 'all' ? '' : channel,
      configured: configured === 'all' ? '' : configured,
    }),
    [page, size, appliedKeyword, activated, channel, configured]
  )

  const { data, isLoading } = useQuery({
    queryKey: [...ACCOUNTS_KEY, params],
    enabled: props.open,
    queryFn: async () => {
      const response = await api.get<{ data: AccountsResponse }>(
        '/api/option/notification_accounts',
        { params }
      )
      return response.data.data
    },
  })

  const items = data?.items ?? []
  const summary = data?.summary
  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / size))

  const resetSelection = () => setSelected(new Map())

  // 关闭弹窗就清空勾选，避免下次打开还带着上一次选的人。
  useEffect(() => {
    if (!props.open) setSelected(new Map())
  }, [props.open])

  const updateFilter = (apply: () => void) => {
    apply()
    setPage(1)
    resetSelection()
  }

  const toggleOne = (row: AccountRow) => {
    setSelected((current) => {
      const next = new Map(current)
      if (next.has(row.id)) next.delete(row.id)
      else next.set(row.id, row.username)
      return next
    })
  }

  const allOnPageSelected =
    items.length > 0 && items.every((row) => selected.has(row.id))

  const togglePage = () => {
    setSelected((current) => {
      const next = new Map(current)
      if (allOnPageSelected) {
        for (const row of items) next.delete(row.id)
      } else {
        for (const row of items) next.set(row.id, row.username)
      }
      return next
    })
  }

  return (
    <>
      <Dialog open={props.open} onOpenChange={props.onOpenChange}>
        <DialogContent className='flex max-h-[85vh] flex-col gap-0 overflow-hidden p-0 sm:max-w-5xl'>
          <DialogHeader className='gap-1 border-b py-3 ps-4 pe-12 text-left'>
            <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
              <DialogTitle>{t('By user')}</DialogTitle>
              {summary ? (
                <div className='flex flex-wrap items-center gap-1.5 text-[11px]'>
                  <span className='bg-muted/70 text-muted-foreground rounded px-1.5 py-0.5'>
                    {t('Activated')} {summary.activated}
                  </span>
                  <span className='bg-muted/70 text-muted-foreground rounded px-1.5 py-0.5'>
                    {t('Unactivated')} {summary.unactivated}
                  </span>
                  <span className='bg-muted/70 text-muted-foreground rounded px-1.5 py-0.5'>
                    {t('Email')} {summary.email_ready}/
                    {summary.email_ready + summary.email_missing}
                  </span>
                </div>
              ) : null}
            </div>
            <DialogDescription>
              {t('Search users and send a notice to the people you select.')}
            </DialogDescription>
          </DialogHeader>

          <div className='bg-muted/20 flex flex-wrap items-center gap-2 border-b px-4 py-2.5'>
            <div className='relative w-full sm:w-60'>
              <Search className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2' />
              <Input
                value={keyword}
                onChange={(event) => setKeyword(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    updateFilter(() => setAppliedKeyword(keyword))
                  }
                }}
                placeholder={t('Search users')}
                className='h-8 pl-8'
              />
            </div>
            <Button
              variant='outline'
              size='sm'
              className='h-8'
              onClick={() => updateFilter(() => setAppliedKeyword(keyword))}
            >
              {t('Search')}
            </Button>
            <Select
              items={activatedOptions}
              value={activated}
              onValueChange={(value) =>
                updateFilter(() => setActivated(value ?? '1'))
              }
            >
              <SelectTrigger className='h-8'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent
                side='bottom'
                align='start'
                alignItemWithTrigger={false}
              >
                <SelectItem value='1'>{t('Activated')}</SelectItem>
                <SelectItem value='0'>{t('Unactivated')}</SelectItem>
                <SelectItem value='all'>{t('All')}</SelectItem>
              </SelectContent>
            </Select>
            <Select
              items={configuredOptions}
              value={configured}
              onValueChange={(value) =>
                updateFilter(() => setConfigured(value ?? 'all'))
              }
            >
              <SelectTrigger className='h-8'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent
                side='bottom'
                align='start'
                alignItemWithTrigger={false}
              >
                <SelectItem value='all'>{t('All')}</SelectItem>
                <SelectItem value='yes'>{t('Configured')}</SelectItem>
                <SelectItem value='no'>{t('Not configured')}</SelectItem>
              </SelectContent>
            </Select>
            <Select
              items={channelOptions}
              value={channel}
              onValueChange={(value) =>
                updateFilter(() => setChannel(value ?? 'all'))
              }
            >
              <SelectTrigger className='h-8'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent
                side='bottom'
                align='start'
                alignItemWithTrigger={false}
              >
                <SelectItem value='all'>{t('Any channel')}</SelectItem>
                {CHANNELS.map((key) => (
                  <SelectItem key={key} value={key}>
                    {t(CHANNEL_LABEL_KEYS[key])}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              variant='ghost'
              size='sm'
              className='ms-auto h-8'
              onClick={() =>
                updateFilter(() => {
                  setKeyword('')
                  setAppliedKeyword('')
                  setActivated('1')
                  setChannel('all')
                  setConfigured('all')
                })
              }
            >
              {t('Reset')}
            </Button>
          </div>

          <div className='min-h-0 flex-1 overflow-auto'>
            <Table>
              <TableHeader>
                <TableRow className='bg-muted/30 hover:bg-transparent'>
                  <TableHead className='w-10 pl-4'>
                    <Checkbox
                      checked={allOnPageSelected}
                      onCheckedChange={togglePage}
                    />
                  </TableHead>
                  <TableHead className='text-xs'>{t('User')}</TableHead>
                  <TableHead className='w-24 text-xs'>{t('Status')}</TableHead>
                  {CHANNELS.map((key) => (
                    <TableHead key={key} className='w-32 text-xs'>
                      {t(CHANNEL_LABEL_KEYS[key])}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {isLoading ? (
                  <TableRow className='hover:bg-transparent'>
                    <TableCell
                      colSpan={7}
                      className='text-muted-foreground py-10 text-center text-sm'
                    >
                      {t('Loading...')}
                    </TableCell>
                  </TableRow>
                ) : items.length === 0 ? (
                  <TableRow className='hover:bg-transparent'>
                    <TableCell
                      colSpan={7}
                      className='text-muted-foreground py-10 text-center text-sm'
                    >
                      {t('No results')}
                    </TableCell>
                  </TableRow>
                ) : (
                  items.map((row) => (
                    <TableRow key={row.id}>
                      <TableCell className='pl-4'>
                        <Checkbox
                          checked={selected.has(row.id)}
                          onCheckedChange={() => toggleOne(row)}
                        />
                      </TableCell>
                      <TableCell className='max-w-56'>
                        <span className='text-sm font-medium'>
                          {row.username}
                        </span>
                        <span className='text-muted-foreground ms-1 text-xs'>
                          #{row.id}
                        </span>
                      </TableCell>
                      <TableCell>
                        <span className='inline-flex items-center gap-1.5 text-xs'>
                          <span
                            className={
                              row.activated
                                ? 'size-1.5 rounded-full bg-emerald-500'
                                : 'size-1.5 rounded-full bg-amber-500'
                            }
                          />
                          <span
                            className={
                              row.activated ? '' : 'text-muted-foreground'
                            }
                          >
                            {row.activated ? t('Activated') : t('Unactivated')}
                          </span>
                        </span>
                      </TableCell>
                      {CHANNELS.map((key) => {
                        const state = row.channels[key]
                        return (
                          <TableCell key={key} className='text-xs'>
                            {state?.configured ? (
                              <span
                                title={state.detail}
                                className='inline-flex max-w-32 items-center gap-1.5'
                              >
                                <Check className='size-3.5 shrink-0 text-emerald-600' />
                                <span className='truncate'>{state.detail}</span>
                              </span>
                            ) : (
                              <span className='text-muted-foreground/40'>
                                —
                              </span>
                            )}
                          </TableCell>
                        )
                      })}
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </div>

          <DialogFooter className='flex-row items-center justify-between gap-2 border-t px-4 py-2.5 sm:justify-between'>
            <span className='text-muted-foreground text-xs'>
              {t('{{count}} selected', { count: selected.size })}
            </span>
            <div className='flex items-center gap-2'>
              <Button
                variant='ghost'
                size='sm'
                className='size-7 p-0'
                aria-label={t('Previous page')}
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
              >
                <ChevronLeft className='size-4' />
              </Button>
              <span className='text-muted-foreground min-w-12 text-center text-xs tabular-nums'>
                {page} / {totalPages}
              </span>
              <Button
                variant='ghost'
                size='sm'
                className='size-7 p-0'
                aria-label={t('Next page')}
                disabled={page >= totalPages}
                onClick={() => setPage(page + 1)}
              >
                <ChevronRight className='size-4' />
              </Button>
              <Button
                size='sm'
                className='ms-1 h-8'
                disabled={selected.size === 0}
                onClick={() => setComposeOpen(true)}
              >
                <Send className='me-1 size-3.5' />
                {t('Send notice')}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <DeliverDialog
        open={composeOpen}
        recipients={Array.from(selected.keys())}
        onClose={() => setComposeOpen(false)}
        onDelivered={() => {
          resetSelection()
          queryClient.invalidateQueries({ queryKey: ACCOUNTS_KEY })
        }}
      />
    </>
  )
}

// 投递失败/跳过的原因，与 service/notify_deliver.go 里的 reason 常量一一对应。
const SKIP_REASON_KEYS: Record<string, string> = {
  not_found: 'User not found',
  disabled: 'Account disabled',
  unactivated: 'Unactivated',
  channel_preference: 'The user turned this channel off',
  email_missing: 'No email address',
  email_failed: 'Email delivery failed',
  site_email_disabled: 'Email is disabled site-wide',
}

const CHANNEL_LABEL_KEYS: Record<ChannelKey, string> = {
  email: 'Email',
  webhook: 'Webhook',
  bark: 'Bark',
  gotify: 'Gotify',
}

function DeliverDialog(props: {
  open: boolean
  recipients: number[]
  onClose: () => void
  onDelivered: () => void
}) {
  const { t } = useTranslation()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [channels, setChannels] = useState<string[]>(['web', 'email'])
  const [force, setForce] = useState(false)
  const [includeUnactivated, setIncludeUnactivated] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [result, setResult] = useState<DeliverResponse | null>(null)

  // 关闭即清空：否则上次的正文与「强制投递 / 包含未激活」会跟到下一次投递。
  useEffect(() => {
    if (props.open) return
    setTitle('')
    setBody('')
    setChannels(['web', 'email'])
    setForce(false)
    setIncludeUnactivated(false)
    setConfirming(false)
    setResult(null)
  }, [props.open])

  const send = useMutation({
    mutationFn: async () => {
      const response = await api.post<{ data: DeliverResponse }>(
        '/api/option/notification_deliver',
        {
          user_ids: props.recipients,
          title,
          body,
          channels,
          force,
          include_unactivated: includeUnactivated,
        }
      )
      return response.data.data
    },
    onSuccess: (delivered) => {
      setResult(delivered)
      setConfirming(false)
      props.onDelivered()
    },
    onError: (error: unknown) => {
      const message =
        (error as { response?: { data?: { message?: string } } })?.response
          ?.data?.message ?? t('Send failed')
      toast.error(message)
      setConfirming(false)
    },
  })

  const toggleChannel = (key: string) => {
    setChannels((current) =>
      current.includes(key)
        ? current.filter((item) => item !== key)
        : [...current, key]
    )
  }

  const ready =
    title.trim() !== '' &&
    body.trim() !== '' &&
    channels.length > 0 &&
    props.recipients.length <= 100

  return (
    <Dialog open={props.open} onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('Send notice')}</DialogTitle>
          <DialogDescription>
            {t('{{count}} selected', {
              count: result ? result.requested : props.recipients.length,
            })}
          </DialogDescription>
        </DialogHeader>

        {result ? (
          <div className='space-y-3'>
            <div className='rounded-md border px-3 py-2 text-sm'>
              {t('Delivered {{delivered}}, skipped {{skipped}}', {
                delivered: result.delivered,
                skipped: result.skipped_total,
              })}
              <p className='text-muted-foreground mt-1 text-xs'>
                {t('In-app message {{web}} · Email {{email}}', {
                  web: result.web,
                  email: result.email,
                })}
              </p>
            </div>
            {(result.web_failed ?? 0) + (result.email_failed ?? 0) > 0 ? (
              <p className='text-warning text-xs'>
                {t('Failed: in-app {{web}}, email {{email}}', {
                  web: result.web_failed ?? 0,
                  email: result.email_failed ?? 0,
                })}
              </p>
            ) : null}
            {result.skipped?.length ? (
              <div className='space-y-1'>
                <div className='text-muted-foreground text-xs'>
                  {t('Skipped users')}
                </div>
                <ul className='max-h-48 space-y-1 overflow-y-auto rounded-md border px-3 py-2 text-xs'>
                  {result.skipped.map((row) => (
                    <li
                      key={row.user_id}
                      className='flex items-center justify-between gap-2'
                    >
                      <span className='truncate'>
                        {row.username || `#${row.user_id}`}
                      </span>
                      <span className='text-muted-foreground shrink-0'>
                        {t(SKIP_REASON_KEYS[row.reason] ?? row.reason)}
                      </span>
                    </li>
                  ))}
                </ul>
                {result.skipped_total > result.skipped.length ? (
                  <p className='text-muted-foreground text-xs'>
                    {t('…and {{count}} more', {
                      count: result.skipped_total - result.skipped.length,
                    })}
                  </p>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : (
          <div className='space-y-3'>
            <div className='space-y-1'>
              <Label>{t('Notice title')}</Label>
              <Input
                value={title}
                maxLength={120}
                onChange={(event) => setTitle(event.target.value)}
              />
            </div>
            <div className='space-y-1'>
              <Label>{t('Content')}</Label>
              <Textarea
                value={body}
                rows={6}
                maxLength={5000}
                onChange={(event) => setBody(event.target.value)}
              />
            </div>
            <div className='flex flex-wrap items-center gap-4'>
              {(['web', 'email'] as const).map((key) => (
                <label key={key} className='flex items-center gap-2 text-sm'>
                  <Checkbox
                    checked={channels.includes(key)}
                    onCheckedChange={() => toggleChannel(key)}
                  />
                  {key === 'web' ? t('In-app message') : t('Email')}
                </label>
              ))}
            </div>
            <div className='flex items-center justify-between gap-2 rounded-md border px-3 py-2'>
              <div>
                <div className='text-sm'>{t('Force delivery')}</div>
                <div className='text-muted-foreground text-xs'>
                  {t("Force delivery ignores each user's channel preferences.")}
                </div>
              </div>
              <Switch checked={force} onCheckedChange={setForce} />
            </div>
            <div className='flex items-center justify-between gap-2 rounded-md border px-3 py-2'>
              <div className='text-sm'>{t('Include unactivated users')}</div>
              <Switch
                checked={includeUnactivated}
                onCheckedChange={setIncludeUnactivated}
              />
            </div>
            {props.recipients.length > 100 ? (
              <p className='text-sm text-amber-600'>
                {t('You can send to at most {{count}} users at a time.', {
                  count: 100,
                })}
              </p>
            ) : null}
            {confirming ? (
              <p className='text-sm text-amber-600'>
                {t('This sends immediately and cannot be undone.')}
              </p>
            ) : null}
          </div>
        )}

        <DialogFooter>
          {result ? (
            <Button onClick={props.onClose}>{t('Close')}</Button>
          ) : (
            <>
              <Button variant='ghost' onClick={props.onClose}>
                {t('Cancel')}
              </Button>
              {confirming ? (
                <Button
                  variant='destructive'
                  disabled={!ready || send.isPending}
                  onClick={() => send.mutate()}
                >
                  {t('Confirm send')}
                </Button>
              ) : (
                <Button disabled={!ready} onClick={() => setConfirming(true)}>
                  {t('Send notice')}
                </Button>
              )}
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
