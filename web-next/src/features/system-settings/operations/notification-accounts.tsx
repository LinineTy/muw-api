// @muw-owned
// 「按用户」的通知配置视图：一行一个用户，带全部通道状态，支持按配置情况筛选，
// 并可直接对选中用户投递自定义通知（站内消息 / 邮件，二次确认）。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronLeft, ChevronRight, Search, Send } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { TableCell, TableRow } from '@/components/ui/table'
import { api } from '@/lib/api'
import {
  EXTERNAL_NOTIFY_CHANNEL_KEYS,
  NOTIFY_CHANNEL_LABEL_KEYS,
} from '@/lib/notify-channels'

import { NotifyDeliverDialog } from './notification-deliver-dialog'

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

const ACCOUNTS_KEY = ['notify-accounts'] as const
const PAGE_SIZE = 20

export function NotifyAccountsDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [page, setPage] = useState(1)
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
      ...EXTERNAL_NOTIFY_CHANNEL_KEYS.map((key) => ({
        value: key,
        label: t(NOTIFY_CHANNEL_LABEL_KEYS[key] ?? key),
      })),
    ],
    [t]
  )

  const params = useMemo(
    () => ({
      page,
      size: PAGE_SIZE,
      keyword: appliedKeyword,
      activated,
      channel: channel === 'all' ? '' : channel,
      configured: configured === 'all' ? '' : configured,
    }),
    [page, appliedKeyword, activated, channel, configured]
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

  const items = useMemo(() => data?.items ?? [], [data])
  const summary = data?.summary
  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / PAGE_SIZE))

  const resetSelection = useCallback(() => setSelected(new Map()), [])

  // 关闭弹窗就清空勾选，避免下次打开还带着上一次选的人。
  useEffect(() => {
    if (!props.open) resetSelection()
  }, [props.open, resetSelection])

  const updateFilter = useCallback(
    (apply: () => void) => {
      apply()
      setPage(1)
      resetSelection()
    },
    [resetSelection]
  )

  const toggleOne = useCallback((row: AccountRow) => {
    setSelected((current) => {
      const next = new Map(current)
      if (next.has(row.id)) next.delete(row.id)
      else next.set(row.id, row.username)
      return next
    })
  }, [])

  const allOnPageSelected =
    items.length > 0 && items.every((row) => selected.has(row.id))

  const togglePage = useCallback(() => {
    setSelected((current) => {
      const next = new Map(current)
      if (allOnPageSelected) {
        for (const row of items) next.delete(row.id)
      } else {
        for (const row of items) next.set(row.id, row.username)
      }
      return next
    })
  }, [allOnPageSelected, items])

  const columns = useMemo(
    () => [
      {
        id: 'select',
        className: 'w-12 ps-4',
        header: (
          <Checkbox
            checked={allOnPageSelected}
            aria-label={t('Select all')}
            onCheckedChange={togglePage}
          />
        ),
      },
      { id: 'user', header: t('User') },
      { id: 'status', className: 'w-24', header: t('Status') },
      ...EXTERNAL_NOTIFY_CHANNEL_KEYS.map((key) => ({
        id: key,
        className: 'w-32',
        header: t(NOTIFY_CHANNEL_LABEL_KEYS[key] ?? key),
      })),
    ],
    [allOnPageSelected, t, togglePage]
  )

  const renderRow = (row: AccountRow) => (
    <TableRow key={row.id}>
      <TableCell className='ps-4'>
        <Checkbox
          checked={selected.has(row.id)}
          aria-label={t('Select row')}
          onCheckedChange={() => toggleOne(row)}
        />
      </TableCell>
      <TableCell className='max-w-56'>
        <span className='text-sm font-medium'>{row.username}</span>
        <span className='text-muted-foreground ms-1 text-xs'>#{row.id}</span>
      </TableCell>
      <TableCell>
        <span className='inline-flex items-center gap-1.5 text-xs'>
          <span
            className={
              row.activated
                ? 'bg-success size-1.5 rounded-full'
                : 'bg-warning size-1.5 rounded-full'
            }
          />
          <span className={row.activated ? '' : 'text-muted-foreground'}>
            {row.activated ? t('Activated') : t('Unactivated')}
          </span>
        </span>
      </TableCell>
      {EXTERNAL_NOTIFY_CHANNEL_KEYS.map((key) => {
        const state = row.channels[key]
        return (
          <TableCell key={key} className='text-xs'>
            {state?.configured ? (
              <span
                title={state.detail}
                className='inline-flex max-w-32 items-center gap-1.5'
              >
                <Check className='text-success size-3.5 shrink-0' />
                <span className='truncate'>{state.detail}</span>
              </span>
            ) : (
              <span className='text-muted-foreground/40'>—</span>
            )}
          </TableCell>
        )
      })}
    </TableRow>
  )

  return (
    <>
      <Dialog open={props.open} onOpenChange={props.onOpenChange}>
        <DialogContent className='flex max-h-[85vh] w-[calc(100%-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-5xl'>
          <DialogHeader className='gap-1 py-3 ps-4 pe-12 text-left'>
            <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
              <DialogTitle>{t('By user')}</DialogTitle>
              {summary ? (
                <div className='flex flex-wrap items-center gap-1.5 text-[11px]'>
                  <span className='surface-tint-70 text-muted-foreground rounded px-1.5 py-0.5'>
                    {t('Activated')} {summary.activated}
                  </span>
                  <span className='surface-tint-70 text-muted-foreground rounded px-1.5 py-0.5'>
                    {t('Unactivated')} {summary.unactivated}
                  </span>
                  <span className='surface-tint-70 text-muted-foreground rounded px-1.5 py-0.5'>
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

          <div className='surface-tint-20 flex flex-wrap items-center gap-2 px-4 py-2.5'>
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
                {EXTERNAL_NOTIFY_CHANNEL_KEYS.map((key) => (
                  <SelectItem key={key} value={key}>
                    {t(NOTIFY_CHANNEL_LABEL_KEYS[key] ?? key)}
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
            <StaticDataTable
              className='rounded-none border-0'
              columns={columns}
              data={isLoading ? [] : items}
              empty={isLoading || items.length === 0}
              emptyClassName='text-muted-foreground py-10'
              emptyContent={
                <span className='text-sm'>
                  {isLoading ? t('Loading...') : t('No results')}
                </span>
              }
              renderRow={renderRow}
            />
          </div>

          <DialogFooter className='surface-tint-20 flex-row items-center justify-between gap-2 px-4 py-2.5 sm:justify-between'>
            <span className='text-muted-foreground text-xs'>
              {t('{{count}} selected', { count: selected.size })}
            </span>
            <div className='flex items-center gap-2'>
              <Button
                variant='ghost'
                size='icon-sm'
                aria-label={t('Go to previous page')}
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
              >
                <ChevronLeft className='size-4' />
              </Button>
              <span
                className='text-muted-foreground min-w-12 text-center text-xs tabular-nums'
                aria-live='polite'
              >
                {page} / {totalPages}
              </span>
              <Button
                variant='ghost'
                size='icon-sm'
                aria-label={t('Go to next page')}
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

      <NotifyDeliverDialog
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
