// @muw-owned
/* eslint-disable react-refresh/only-export-components -- 组件与它的常量/类型同文件是项目既有惯例 */
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, CheckCheck, Inbox, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  deleteNotifications,
  deleteNotificationsByScope,
  getUserNotifications,
  markAllNotificationsRead,
  markNotificationsRead,
} from '../api'
import type { UserNotificationItem, UserNotificationPage } from '../types'

export const USER_NOTIFICATIONS_QUERY_KEY = ['user-notifications']

/** 未读轮询间隔：上游巡检 30 分钟一轮，1 分钟拉一次已足够及时，也不压服务器。 */
const UNREAD_POLL_MS = 60 * 1000

/**
 * 消息类型分栏：顺序即展示顺序，label 是 i18n key。
 *
 * value 支持逗号分隔的多个类型：账号安全、订阅等事件类型太多，逐个开页签会挤满
 * 弹窗，按用户能理解的口径归组（接口对多类型按 IN 查询）。
 */
const NOTIFICATION_TABS: { key: string; value: string; label: string }[] = [
  { key: 'all', value: '', label: 'All' },
  { key: 'quota_exceed', value: 'quota_exceed', label: 'Quota' },
  { key: 'channel_update', value: 'channel_update', label: 'Upstream Updates' },
  { key: 'channel_test', value: 'channel_test', label: 'Channel Test' },
  { key: 'account_probe', value: 'account_probe', label: 'Account Probe' },
  {
    key: 'wallet',
    value:
      'topup_success,redemption_claim,quota_adjusted,space_purchase,payment_failed',
    label: 'Wallet',
  },
  {
    key: 'security',
    value:
      'security_password,security_2fa,security_passkey,security_oauth,security_session,security_token,security_login',
    label: 'Security',
  },
  {
    key: 'account',
    value:
      'user_status,invite_activated,group_change,credit_change,api_domain_change,admin_notice',
    label: 'Account',
  },
  {
    key: 'subscription',
    value:
      'subscription_changed,subscription_expiring,subscription_auto_renew_failed,subscription_ended',
    label: 'Subscription',
  },
  { key: 'announcement', value: 'announcement', label: 'Announcements' },
]

/**
 * 站内消息查询：边栏角标与消息弹窗**共用一份缓存**。
 *
 * 所有登录用户都会收站内消息（额度告警、账户探测失败等），入口对所有人开放；
 * `unread` 与 `counts` 始终是全量口径，所以切分栏不会把角标算少。
 */
export function useUserNotifications(notifyType = '') {
  return useQuery({
    queryKey: [...USER_NOTIFICATIONS_QUERY_KEY, notifyType],
    queryFn: () =>
      getUserNotifications({
        page: 1,
        page_size: 20,
        type: notifyType || undefined,
      }),
    refetchInterval: UNREAD_POLL_MS,
    staleTime: 30 * 1000,
  })
}

/**
 * 标为已读的本地乐观更新：命中的未读条目补上 read_at，角标按**真正被翻成已读的条数**递减。
 *
 * 服务端的 `unread` 是"全部未读"（不受分页影响），所以只能减本页真正变化的条数 ——
 * 用 ids.length 直接减，重复点已读的行会把角标算多。
 */
function applyMarkedRead(
  old: UserNotificationPage | undefined,
  ids: number[]
): UserNotificationPage | undefined {
  if (!old || ids.length === 0) return old
  const idSet = new Set(ids)
  const now = Math.floor(Date.now() / 1000)
  let touched = 0
  const items = old.items.map((item) => {
    if (item.read_at !== 0 || !idSet.has(item.id)) return item
    touched += 1
    return { ...item, read_at: now }
  })
  if (touched === 0) return old
  return { ...old, unread: Math.max(0, old.unread - touched), items }
}

function NotificationRow({
  item,
  marking,
  deleting,
  onMarkRead,
  onDelete,
}: {
  item: UserNotificationItem
  marking: boolean
  deleting: boolean
  onMarkRead: (id: number) => void
  onDelete: (id: number) => void
}) {
  const { t } = useTranslation()
  const unread = item.read_at === 0

  return (
    <div
      data-unread={unread ? 'true' : undefined}
      className={cn(
        'flex flex-col gap-1 rounded-lg border p-3',
        unread && 'border-primary/30 bg-primary/5'
      )}
    >
      <div className='flex items-center gap-2'>
        {unread && (
          <span
            className='bg-primary size-1.5 shrink-0 rounded-full'
            aria-hidden='true'
          />
        )}
        <span className='min-w-0 flex-1 truncate text-sm font-medium'>
          {item.title}
        </span>
        <span className='text-muted-foreground shrink-0 text-xs tabular-nums'>
          {formatTimestampToDate(item.created_at, 'seconds')}
        </span>
        {unread && (
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  disabled={marking}
                  onClick={() => onMarkRead(item.id)}
                  aria-label={t('Mark as read')}
                  data-testid={`notification-mark-read-${item.id}`}
                />
              }
            >
              <Check className='size-3.5' />
            </TooltipTrigger>
            <TooltipContent>{t('Mark as read')}</TooltipContent>
          </Tooltip>
        )}
        {/* 删除按钮常驻显示（不做 hover 才出现）：触屏上没有 hover，藏起来就点不到 */}
        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                className='text-muted-foreground hover:text-destructive shrink-0'
                disabled={deleting}
                onClick={() => onDelete(item.id)}
                aria-label={t('Delete notification')}
                data-testid={`notification-delete-${item.id}`}
              />
            }
          >
            <Trash2 className='size-3.5' />
          </TooltipTrigger>
          <TooltipContent>{t('Delete notification')}</TooltipContent>
        </Tooltip>
      </div>
      {/* 后端正文是纯文本台账（带换行），按 pre-wrap 原样展示，不解析 HTML */}
      <p className='text-muted-foreground text-xs whitespace-pre-wrap'>
        {item.content}
      </p>
    </div>
  )
}

/**
 * 站内消息弹窗。入口是左侧细条的铃铛球（原「公告卡开关」位置 —— 公告开关已经
 * 并入「组件 / 鲸鱼」弹窗，两处能关同一个东西只会让人困惑过）。
 *
 * 已读策略（2026-09-21定）：**打开不再把未读一次清空**——一点开角标就没了，
 * 分不清新到的是哪条、也看不到"读一条少一条"。现在每条未读行右侧有「标为已读」，
 * 点一下该条已读、角标 -1；要一次清完用列表上方的「全部已读」。
 * 角标与列表共用同一份缓存，两边永远同步。
 *
 * 删除策略：每条右侧常驻一个删除按钮（直接删，不弹窗）；列表上方「清空已读」直接清、
 * 「清空全部」不可撤销所以弹一次确认。删除成功后重拉列表，列表与角标一起刷新。
 */
export function NotificationsDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [activeType, setActiveType] = useState('')
  const queryKey = [...USER_NOTIFICATIONS_QUERY_KEY, activeType]
  const { data, isLoading } = useUserNotifications(activeType)
  const [clearAllOpen, setClearAllOpen] = useState(false)
  const items = data?.items ?? []
  const unread = data?.unread ?? 0
  // 已读条数走服务端总数（total 是全部消息，unread 是全部未读），不受当前页影响
  const readCount = Math.max(0, (data?.total ?? 0) - unread)

  // 标记失败（网络 / 服务端拒绝）就把缓存拉回服务端真实状态：角标宁可回到未读，
  // 也不能少算了却没人知道
  const resync = () =>
    queryClient.invalidateQueries({ queryKey: USER_NOTIFICATIONS_QUERY_KEY })
  const counts = data?.counts ?? []
  const typesOf = (value: string) => value.split(',').filter(Boolean)
  // 只有一种类型时不必分栏；有几种就显示几种（加上「全部」）
  const tabs = NOTIFICATION_TABS.filter(
    (tab) =>
      tab.value === '' ||
      typesOf(tab.value).some((type) =>
        counts.some((c) => c.type === type && c.total > 0)
      )
  )
  const typeUnread = (value: string) =>
    value === ''
      ? unread
      : typesOf(value).reduce(
          (sum, type) =>
            sum + (counts.find((c) => c.type === type)?.unread ?? 0),
          0
        )

  const markRead = useMutation({
    mutationFn: (ids: number[]) => markNotificationsRead(ids),
    onMutate: (ids) => {
      queryClient.setQueryData<UserNotificationPage>(queryKey, (old) =>
        applyMarkedRead(old, ids)
      )
    },
    onError: resync,
  })

  const markAll = useMutation({
    mutationFn: markAllNotificationsRead,
    onMutate: () => {
      queryClient.setQueryData<UserNotificationPage>(queryKey, (old) => {
        if (!old) return old
        const marked =
          applyMarkedRead(
            old,
            old.items.map((item) => item.id)
          ) ?? old
        // 服务端清的是全部未读（不止本页），角标直接归零
        return { ...marked, unread: 0 }
      })
    },
    onError: resync,
  })

  // 删除（单条 / 按范围清空）：不做乐观更新，等服务端确认后重拉列表 ——
  // 列表与角标都来自这一份缓存，重拉后删掉的条目自然消失，不留幽灵行
  const removeOne = useMutation({
    mutationFn: (ids: number[]) => deleteNotifications(ids),
    onSuccess: resync,
    onError: resync,
  })

  const clearByScope = useMutation({
    mutationFn: (onlyRead: boolean) => deleteNotificationsByScope(onlyRead),
    onSuccess: (_deleted, onlyRead) => {
      // 「清空全部」确认弹窗成功后自己关上；失败则留着让用户重试或取消
      if (!onlyRead) setClearAllOpen(false)
      void resync()
    },
    onError: resync,
  })

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        title={t('Notifications')}
        contentClassName='sm:max-w-xl'
        contentHeight='min(60vh, 32rem)'
      >
        {counts.length > 0 && (
          <div
            className='mb-2 flex flex-wrap items-center gap-1'
            data-testid='notifications-tabs'
          >
            {tabs.map((tab) => {
              const badge = typeUnread(tab.value)
              const active = activeType === tab.value
              return (
                <button
                  key={tab.key}
                  type='button'
                  onClick={() => setActiveType(tab.value)}
                  data-testid={`notifications-tab-${tab.key}`}
                  data-active={active}
                  className={cn(
                    'rounded-md px-2 py-1 text-xs transition-colors',
                    active
                      ? 'bg-accent text-foreground'
                      : 'text-muted-foreground hover:text-foreground'
                  )}
                >
                  {t(tab.label)}
                  {badge > 0 && (
                    <span className='bg-destructive/90 ml-1 rounded-full px-1 text-[9px] leading-4 text-white tabular-nums'>
                      {badge > 99 ? '99+' : badge}
                    </span>
                  )}
                </button>
              )
            })}
          </div>
        )}
        {isLoading && items.length === 0 ? (
          <p className='text-muted-foreground p-3 text-sm'>{t('Loading...')}</p>
        ) : items.length === 0 ? (
          <div className='text-muted-foreground flex flex-col items-center gap-2 py-10 text-sm'>
            <Inbox className='size-6' aria-hidden='true' />
            {t('No notifications yet')}
          </div>
        ) : (
          <div className='flex flex-col gap-2' data-testid='notifications-list'>
            <div className='flex flex-wrap items-center justify-end gap-1'>
              {unread > 0 && (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='text-muted-foreground hover:text-foreground'
                  disabled={markAll.isPending}
                  onClick={() => markAll.mutate()}
                  aria-label={t('Mark all as read')}
                  data-testid='notifications-mark-all'
                >
                  <CheckCheck className='size-3.5' />
                  {t('Mark all as read')}
                </Button>
              )}
              {readCount > 0 && (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='text-muted-foreground hover:text-foreground'
                  disabled={clearByScope.isPending}
                  onClick={() => clearByScope.mutate(true)}
                  aria-label={t('Clear read')}
                  data-testid='notifications-clear-read'
                >
                  <Trash2 className='size-3.5' />
                  {t('Clear read')}
                </Button>
              )}
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='text-muted-foreground hover:text-destructive'
                disabled={clearByScope.isPending}
                onClick={() => setClearAllOpen(true)}
                aria-label={t('Clear all')}
                data-testid='notifications-clear-all'
              >
                <Trash2 className='size-3.5' />
                {t('Clear all')}
              </Button>
            </div>
            {items.map((item) => (
              <NotificationRow
                key={item.id}
                item={item}
                marking={markRead.isPending}
                deleting={removeOne.isPending}
                onMarkRead={(id) => markRead.mutate([id])}
                onDelete={(id) => removeOne.mutate([id])}
              />
            ))}
          </div>
        )}
      </Dialog>
      {/* 清空全部不可撤销，弹一次确认；清空已读与单条删除不弹 */}
      <ConfirmDialog
        open={clearAllOpen}
        onOpenChange={setClearAllOpen}
        title={t('Clear all notifications?')}
        desc={t('This action cannot be undone.')}
        confirmText={t('Clear all')}
        destructive
        isLoading={clearByScope.isPending}
        handleConfirm={() => clearByScope.mutate(false)}
      />
    </>
  )
}
