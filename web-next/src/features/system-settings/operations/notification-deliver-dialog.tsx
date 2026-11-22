// @muw-owned
// 自定义通知的投递弹窗：写标题正文 → 二次确认 → 展示投递结果与被跳过的原因。
// 与列表弹窗分开维护：这里只管「发一条」，选人交给调用方。
import { useMutation } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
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
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'

type DeliverSkipped = {
  user_id: number
  username: string
  reason: string
}

export type DeliverResponse = {
  requested: number
  delivered: number
  web: number
  email: number
  web_failed?: number
  email_failed?: number
  skipped_total: number
  skipped?: DeliverSkipped[]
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
  web_failed: 'In-app delivery failed',
}

export const ADMIN_NOTICE_MAX_RECIPIENTS = 100

export function NotifyDeliverDialog(props: {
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
    props.recipients.length <= ADMIN_NOTICE_MAX_RECIPIENTS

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
              <Label htmlFor='admin-notice-title'>{t('Notice title')}</Label>
              <Input
                id='admin-notice-title'
                value={title}
                maxLength={120}
                onChange={(event) => setTitle(event.target.value)}
              />
            </div>
            <div className='space-y-1'>
              <Label htmlFor='admin-notice-body'>{t('Content')}</Label>
              <Textarea
                id='admin-notice-body'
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
            {props.recipients.length > ADMIN_NOTICE_MAX_RECIPIENTS ? (
              <p className='text-warning text-sm'>
                {t('You can send to at most {{count}} users at a time.', {
                  count: ADMIN_NOTICE_MAX_RECIPIENTS,
                })}
              </p>
            ) : null}
            {confirming ? (
              <p className='text-warning text-sm'>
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
