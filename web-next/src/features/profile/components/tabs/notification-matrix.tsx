// @muw-owned
// 通知矩阵：行是通知类型、列是渠道。站内消息那一列锁死（站点口径：零配置、必然可达）。
// 这里只改「用户侧勾选」，站点整条通道被管理员关掉时整列置灰。
import { useQuery } from '@tanstack/react-query'
import { Check, Lock } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'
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

import { NOTIFICATION_METHODS } from '../../constants'
import type { UserSettingsForm } from '../../lib/user-settings'
import type { NotifyType } from '../../types'

type SelfNotifyType = {
  type: string
  title: string
  audience: 'user' | 'admin'
  trigger: string
  recipients: string
  editable: boolean
  channels: string[]
}

type SelfNotifyChannel = {
  key: string
  enabled: boolean
  configured: boolean
  site_enabled: boolean
  detail: string
}

type SelfNotifyResponse = {
  success: boolean
  data: {
    types: SelfNotifyType[]
    channels: SelfNotifyChannel[]
    notify_types: string[]
    matrix: Record<string, string[]>
  }
}

const SELF_NOTIFY_KEY = ['self-notify-profile'] as const

type NotificationMatrixProps = {
  settings: UserSettingsForm
  onFieldChange: <K extends keyof UserSettingsForm>(
    field: K,
    value: UserSettingsForm[K]
  ) => void
}

export function NotificationMatrix({
  settings,
  onFieldChange,
}: NotificationMatrixProps) {
  const { t } = useTranslation()
  const seeded = useRef(false)

  const { data } = useQuery({
    queryKey: SELF_NOTIFY_KEY,
    queryFn: async () => {
      // 后端路由是 /api/user/notify；/api/user/self/notify 会落到管理员路由的
      // :id=「self」上，root 拿到的是错误体 ⇒ data 为 undefined。
      const response = await api.get<SelfNotifyResponse>('/api/user/notify')
      // 形状不对时按「没有目录」处理（页面整块不渲染），不要把它升级成一条错误提示
      return response.data?.data ?? null
    },
  })

  // 首次拿到目录时把默认值落进表单：之后所有编辑都在显式清单上做，语义没有歧义
  useEffect(() => {
    if (!data || seeded.current) return
    seeded.current = true
    if (Object.keys(settings.notify_matrix ?? {}).length > 0) return
    const next: Record<string, NotifyType[]> = {}
    for (const entry of data.types ?? []) {
      next[entry.type] = entry.channels as NotifyType[]
    }
    onFieldChange('notify_matrix', next)
  }, [data, onFieldChange, settings.notify_matrix])

  if (!data) return null

  // 目录可能不完整（老后端 / 测试桩），缺字段就当作没有可配置的类型
  const types = data.types ?? []
  if (types.length === 0) return null

  const enabledChannels = new Set<string>(settings.notify_types)
  const siteState = new Map(
    (data.channels ?? []).map((ch) => [ch.key, ch.site_enabled])
  )

  const rowChannels = (entry: SelfNotifyType): NotifyType[] =>
    (settings.notify_matrix?.[entry.type] ?? entry.channels) as NotifyType[]

  const toggle = (entry: SelfNotifyType, channel: NotifyType) => {
    if (channel === 'web' || !enabledChannels.has(channel)) return
    if (siteState.get(channel) === false) return
    const current = rowChannels(entry)
    const next = current.includes(channel)
      ? current.filter((item) => item !== channel)
      : [...current, channel]
    if (!next.includes('web')) next.push('web')
    onFieldChange('notify_matrix', {
      ...(settings.notify_matrix ?? {}),
      [entry.type]: next,
    })
  }

  return (
    <div className='space-y-3'>
      <div className='space-y-0.5'>
        <Label>{t('Channels per notification')}</Label>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Pick which enabled channels each notification uses. In-app messages always stay on.'
          )}
        </p>
      </div>

      <div className='overflow-x-auto'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className='min-w-48'>
                {t('Notification Types')}
              </TableHead>
              {NOTIFICATION_METHODS.map((method) => {
                const siteEnabled = siteState.get(method.value) !== false
                const channelEnabled =
                  method.value === 'web' || enabledChannels.has(method.value)
                return (
                  <TableHead
                    key={method.value}
                    className={cn(
                      'text-center',
                      (!siteEnabled || !channelEnabled) && 'opacity-40'
                    )}
                  >
                    <span className='inline-flex items-center gap-1'>
                      {t(method.label)}
                      {method.value === 'web' ? (
                        <Lock className='h-3 w-3' />
                      ) : null}
                    </span>
                  </TableHead>
                )
              })}
            </TableRow>
          </TableHeader>
          <TableBody>
            {types.map((entry) => {
              const active = rowChannels(entry)
              return (
                <TableRow key={entry.type}>
                  <TableCell>
                    <div className='text-sm font-medium'>{entry.title}</div>
                    <div className='text-muted-foreground max-w-80 text-xs'>
                      {entry.trigger}
                    </div>
                  </TableCell>
                  {NOTIFICATION_METHODS.map((method) => {
                    const siteEnabled = siteState.get(method.value) !== false
                    const channelEnabled =
                      method.value === 'web' ||
                      enabledChannels.has(method.value)
                    const checked =
                      method.value === 'web' || active.includes(method.value)
                    const locked = method.value === 'web'
                    const disabled = locked || !channelEnabled || !siteEnabled
                    return (
                      <TableCell key={method.value} className='text-center'>
                        <button
                          type='button'
                          aria-label={`${entry.title} ${t(method.label)}`}
                          aria-pressed={checked}
                          disabled={disabled}
                          onClick={() => toggle(entry, method.value)}
                          className={cn(
                            'inline-flex h-6 w-6 items-center justify-center rounded-md border transition',
                            checked
                              ? 'border-primary bg-primary text-primary-foreground'
                              : 'border-border text-transparent',
                            disabled && 'cursor-not-allowed opacity-40'
                          )}
                        >
                          <Check className='h-3.5 w-3.5' />
                        </button>
                      </TableCell>
                    )
                  })}
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>
      <p className='text-muted-foreground text-xs'>
        {t(
          'A greyed column means the site or your channel settings do not enable that channel.'
        )}
      </p>
    </div>
  )
}
