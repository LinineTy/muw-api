// @muw-owned
// 用户的通知配置（只读）：管理员看用户配了哪些通道、每个通知类型走哪些渠道，但不代为修改。
import { useQuery } from '@tanstack/react-query'
import { Check } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

type UserNotifyChannel = {
  key: string
  enabled: boolean
  configured: boolean
  site_enabled: boolean
  detail: string
}

type UserNotifyProfile = {
  id: number
  username: string
  display_name: string
  email: string
  notify_types: string[]
  matrix: Record<string, string[]>
  channels: UserNotifyChannel[]
  effective: Record<string, string[]>
  titles: Record<string, string>
  channel_notify_enabled?: boolean
}

type UserNotifyResponse = { success: boolean; data: UserNotifyProfile }

const CHANNEL_ORDER = ['web', 'email', 'webhook', 'bark', 'gotify']

const CHANNEL_LABEL_KEYS: Record<string, string> = {
  web: 'In-app',
  email: 'Email',
  webhook: 'Webhook',
  bark: 'Bark',
  gotify: 'Gotify',
}

export function UserNotifyDialog({
  userId,
  open,
  onOpenChange,
}: {
  userId: number | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()

  const { data, isFetching } = useQuery({
    queryKey: ['user-notify-profile', userId],
    enabled: open && Boolean(userId),
    queryFn: async () => {
      const response = await api.get<UserNotifyResponse>(
        `/api/user/${userId}/notify`
      )
      return response.data.data
    },
  })

  const channels = data?.channels ?? []
  const typeKeys = Object.keys(data?.effective ?? {})

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>
            {t('Notification settings of {{name}}', {
              name: data?.display_name || data?.username || '',
            })}
          </DialogTitle>
          <DialogDescription>
            {t('Read-only. Users manage these switches themselves.')}
          </DialogDescription>
        </DialogHeader>

        {isFetching && !data ? (
          <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
        ) : !data ? (
          <p className='text-muted-foreground text-sm'>{t('No data')}</p>
        ) : (
          <div className='space-y-4'>
            <div className='grid gap-2 sm:grid-cols-2 lg:grid-cols-3'>
              {CHANNEL_ORDER.map((key) => {
                const channel = channels.find((item) => item.key === key)
                if (!channel) return null
                return (
                  <div key={key} className='rounded-md border px-3 py-2'>
                    <div className='flex items-center justify-between gap-2'>
                      <span className='text-sm font-medium'>
                        {t(CHANNEL_LABEL_KEYS[key])}
                      </span>
                      {channel.enabled ? (
                        <Badge variant='secondary'>{t('Enabled')}</Badge>
                      ) : (
                        <Badge variant='outline'>{t('Off')}</Badge>
                      )}
                    </div>
                    <div className='text-muted-foreground mt-1 text-xs break-all'>
                      {channel.detail || '—'}
                    </div>
                    {!channel.site_enabled ? (
                      <div className='text-destructive mt-1 text-xs'>
                        {t('Disabled site-wide')}
                      </div>
                    ) : null}
                  </div>
                )
              })}
            </div>

            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className='min-w-40'>
                      {t('Notification Types')}
                    </TableHead>
                    {CHANNEL_ORDER.map((key) => (
                      <TableHead key={key} className='text-center'>
                        {t(CHANNEL_LABEL_KEYS[key])}
                      </TableHead>
                    ))}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {typeKeys.map((type) => (
                    <TableRow key={type}>
                      <TableCell className='text-sm'>
                        {data.titles?.[type] ?? type}
                      </TableCell>
                      {CHANNEL_ORDER.map((key) => {
                        const on = (data.effective[type] ?? []).includes(key)
                        return (
                          <TableCell key={key} className='text-center'>
                            <span
                              className={cn(
                                'inline-flex h-5 w-5 items-center justify-center rounded border',
                                on
                                  ? 'border-primary bg-primary text-primary-foreground'
                                  : 'border-border text-transparent'
                              )}
                            >
                              <Check className='h-3 w-3' />
                            </span>
                          </TableCell>
                        )
                      })}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
