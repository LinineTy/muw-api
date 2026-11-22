// @muw-owned
/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import {
  Bell,
  BellRing,
  Mail,
  MessageSquareText,
  Plus,
  Server,
  Settings2,
  Webhook,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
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
import { useStatus } from '@/hooks/use-status'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { NOTIFICATION_METHODS } from '../../constants'
import { useSelfNotifyProfile } from '../../lib/self-notify'
import type { UserSettingsForm } from '../../lib/user-settings'
import type { NotifyType, UserProfile } from '../../types'
import {
  PolicyBadge,
  PREFERENCE_KEY_UPSTREAM_NOTIFY,
  usePreferencePolicy,
} from '../preference-policy'

const NOTIFICATION_ICONS: Record<NotifyType, typeof Mail> = {
  email: Mail,
  webhook: Webhook,
  bark: Bell,
  gotify: Server,
  // 站内消息：用「消息气泡」。原先是收件箱（Inbox）——小尺寸下和邮箱的 Mail 信封
  // 太像，五个选项里两个几乎分不出来（2026-09-21）
  web: MessageSquareText,
}

type NotificationFieldsProps = {
  /** 只为读管理员偏好策略（强制开启 / 禁止修改），不传就当作没有策略 */
  profile?: UserProfile | null
  settings: UserSettingsForm
  onFieldChange: <K extends keyof UserSettingsForm>(
    field: K,
    value: UserSettingsForm[K]
  ) => void
}

/** 通知方式与各渠道参数（「设置」卡的通知页签）。 */
export function NotificationFields(props: NotificationFieldsProps) {
  const { t } = useTranslation()
  const { settings, onFieldChange, profile } = props
  // 上游模型更新通知是同一份偏好在「通知」页签的唯一入口（「偏好」页签不再重复渲染），
  // 管理员策略里的强制开启 / 禁止修改一并在这里生效。
  const { forceOnSet, lockedSet } = usePreferencePolicy(
    profile?.preference_policy
  )
  const upstreamNotifyForced = forceOnSet.has(PREFERENCE_KEY_UPSTREAM_NOTIFY)
  const upstreamNotifyLocked = lockedSet.has(PREFERENCE_KEY_UPSTREAM_NOTIFY)
  const notifyTypes = settings.notify_types
  const has = (type: NotifyType) => notifyTypes.includes(type)
  // 编辑中的通道：null = 没开弹窗
  const [editingChannel, setEditingChannel] = useState<NotifyType | null>(null)
  const [pickerOpen, setPickerOpen] = useState(false)
  // 余额提醒的开关与阈值都收进弹窗，页面上只留一行轻量状态（学 DeepSeek 的写法：
  // 余额预警不该占主位，用户点「设置」才进细节）
  const [quotaDialogOpen, setQuotaDialogOpen] = useState(false)
  // 「通知邮箱」留空时回落到账户邮箱；账户本身没绑邮箱，这条通道就是发不出去的
  const accountEmail = useAuthStore((state) => state.auth.user?.email) ?? ''
  // LinuxDO 登录会下发隐私中继地址，它是站外通知的实际收件地址
  const notifyEmail = profile?.notify_email ?? ''
  // 系统没配发信服务器时，邮件通道对任何人都是发不出去的（后端 SendEmail 直接返回
  // "SMTP server is not configured"）。status 未返回该字段时按可用处理，避免误报。
  const { status } = useStatus()
  const smtpConfigured = status?.smtp_configured !== false
  // 以「设置卡」拿到的 profile 为准（它是权威来源），拿不到才回落到登录态
  const authRole = useAuthStore((state) => state.auth.user?.role)
  const isSuperAdmin = (profile?.role ?? authRole) === ROLE.SUPER_ADMIN
  // 未设置过的用户默认接收余额提醒；渠道通知默认只有 root 收（与后端一致）
  const quotaWarningEnabled = settings.quota_warning_enabled
  const channelNotifyEnabled = settings.channel_notify_enabled ?? isSuperAdmin
  // 站点关掉余额提醒后，个人开关不起作用
  const siteQuotaRemindEnabled = status?.quota_remind_enabled !== false

  // 通道的地址/令牌是否已经填了：邮箱留空表示用账户邮箱，算已配置
  const channelConfigured = (method: NotifyType) => {
    switch (method) {
      case 'email':
        return (
          smtpConfigured &&
          (settings.notification_email.trim() !== '' ||
            accountEmail.trim() !== '' ||
            notifyEmail.trim() !== '')
        )
      case 'webhook':
        return settings.webhook_url.trim() !== ''
      case 'bark':
        return settings.bark_url.trim() !== ''
      case 'gotify':
        return (
          settings.gotify_url.trim() !== '' &&
          settings.gotify_token.trim() !== ''
        )
      default:
        // 站内消息零配置
        return true
    }
  }

  // 站点层关掉的通道：用户这边的勾选与配置都不再生效，界面必须能看出来
  const { data: notifyProfile } = useSelfNotifyProfile()
  const siteChannelOff = (method: NotifyType) =>
    (notifyProfile?.channels ?? []).some(
      (channel) => channel.key === method && channel.site_enabled === false
    )

  const enabledMethods = NOTIFICATION_METHODS.filter((method) =>
    has(method.value)
  )
  const availableMethods = NOTIFICATION_METHODS.filter(
    (method) => !has(method.value)
  )

  const enableChannel = (method: NotifyType) => {
    if (has(method)) return
    const next = [...notifyTypes, method]
    onFieldChange('notify_types', next)
    // 历史单选字段跟着第一项走，旧前端/旧接口仍能读到合理值
    onFieldChange('notify_type', next[0])
    setPickerOpen(false)
    // 站内消息零配置，加进来就可以收工；其余通道顺手把配置弹窗打开
    if (method !== 'web') setEditingChannel(method)
  }

  const disableChannel = (method: NotifyType) => {
    // 站内消息是唯一零配置、必然可达的通道，站点不允许关闭
    if (method === 'web') return
    // 后端要求至少一条通道：最后一条不给停
    if (notifyTypes.length <= 1) return
    const next = notifyTypes.filter((item) => item !== method)
    onFieldChange('notify_types', next)
    onFieldChange('notify_type', next[0])
    setEditingChannel(null)
  }

  const editingMethod = editingChannel
    ? NOTIFICATION_METHODS.find((method) => method.value === editingChannel)
    : undefined

  return (
    <div className='space-y-4 @md/content:space-y-6'>
      {/* 按通知类型开关：余额提醒对所有人，渠道 / 上游更新只对管理员 */}
      <div className='space-y-3'>
        <div className='space-y-0.5'>
          <Label>{t('Notifications to receive')}</Label>
        </div>

        <div className='flex flex-wrap items-center gap-x-2 gap-y-1'>
          <span
            className={cn(
              'inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs',
              quotaWarningEnabled
                ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                : 'bg-muted text-muted-foreground'
            )}
          >
            <BellRing className='h-3 w-3' />
            {quotaWarningEnabled
              ? t('Balance alert is on')
              : t('Balance alert is off')}
          </span>
          {quotaWarningEnabled && (
            <span className='text-muted-foreground text-xs'>
              {t('Reminds below {{amount}}', {
                amount: settings.quota_warning_threshold.toLocaleString(),
              })}
            </span>
          )}
          {!siteQuotaRemindEnabled && (
            <span className='text-xs text-amber-500'>
              {t('No notifications are available to you right now')}
            </span>
          )}
          <button
            type='button'
            onClick={() => setQuotaDialogOpen(true)}
            className='text-primary text-xs underline underline-offset-4'
          >
            {t('Configure')}
          </button>
        </div>

        {isSuperAdmin && (
          <div className='flex items-start justify-between gap-4'>
            <div className='space-y-0.5'>
              <Label htmlFor='channelNotifyEnabled' className='font-medium'>
                {t('Channel notifications')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'When a channel is disabled or re-enabled automatically, or a test of all channels finishes'
                )}
              </p>
            </div>
            <Switch
              id='channelNotifyEnabled'
              aria-label={t('Channel notifications')}
              checked={channelNotifyEnabled}
              onCheckedChange={(checked) =>
                onFieldChange('channel_notify_enabled', checked)
              }
            />
          </div>
        )}

        {isSuperAdmin && (
          <div className='flex items-start justify-between gap-4'>
            <div className='space-y-0.5'>
              <div className='flex flex-wrap items-center gap-2'>
                <Label htmlFor='upstreamModelUpdates' className='font-medium'>
                  {t('Upstream Model Updates')}
                </Label>
                <PolicyBadge
                  forced={upstreamNotifyForced}
                  locked={upstreamNotifyLocked}
                />
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Only available for admins. When enabled, you will receive a summary notification via your selected method when the scheduled model check detects upstream model changes or check failures.'
                )}
              </p>
            </div>
            <Switch
              id='upstreamModelUpdates'
              aria-label={t('Upstream Model Updates')}
              checked={
                upstreamNotifyForced ||
                settings.upstream_model_update_notify_enabled
              }
              disabled={upstreamNotifyForced || upstreamNotifyLocked}
              onCheckedChange={(checked) =>
                onFieldChange('upstream_model_update_notify_enabled', checked)
              }
            />
          </div>
        )}
      </div>

      {/* 通知方式：只给已启用的通道各一张小卡，参数收进弹窗 */}
      <div className='space-y-2.5'>
        <Label>{t('Notification Method')}</Label>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Select one or more channels; every selected channel receives the same message'
          )}
        </p>
        <div className='flex flex-wrap gap-2'>
          {enabledMethods.map((method) => {
            const Icon = NOTIFICATION_ICONS[method.value]
            const configured = channelConfigured(method.value)
            const siteOff = siteChannelOff(method.value)
            return (
              <button
                key={method.value}
                type='button'
                onClick={() => setEditingChannel(method.value)}
                className={cn(
                  'flex min-h-14 w-full max-w-52 items-center gap-2.5 rounded-lg border px-3 py-2.5 text-left transition',
                  'hover:bg-muted/60 focus-visible:ring-ring/50 focus-visible:ring-[3px] focus-visible:outline-none',
                  !configured && 'border-amber-500/50',
                  siteOff && 'border-dashed opacity-70'
                )}
              >
                <Icon className='h-4 w-4 shrink-0' />
                <span className='flex min-w-0 flex-1 flex-col'>
                  <span className='truncate text-sm font-medium'>
                    {t(method.label)}
                  </span>
                  <span
                    className={cn(
                      'text-[10px] leading-none',
                      siteOff
                        ? 'text-destructive'
                        : configured
                          ? 'text-muted-foreground/70'
                          : 'text-amber-500'
                    )}
                  >
                    {siteOff
                      ? t('Disabled site-wide')
                      : configured
                        ? t('Configured')
                        : t('Not configured')}
                  </span>
                </span>
                <Settings2 className='text-muted-foreground/60 h-3.5 w-3.5 shrink-0' />
              </button>
            )
          })}

          {availableMethods.length > 0 && (
            <button
              type='button'
              onClick={() => setPickerOpen(true)}
              className='border-muted-foreground/30 text-muted-foreground hover:bg-muted/60 hover:text-foreground focus-visible:ring-ring/50 flex min-h-14 w-full max-w-52 items-center justify-center gap-2 rounded-lg border border-dashed px-3 py-2.5 text-sm transition focus-visible:ring-[3px] focus-visible:outline-none'
            >
              <Plus className='h-4 w-4' />
              {t('Add channel')}
            </button>
          )}
        </div>
      </div>

      {/* 余额提醒：开关与阈值都在这里配 */}
      <Dialog open={quotaDialogOpen} onOpenChange={setQuotaDialogOpen}>
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>{t('Low balance reminder')}</DialogTitle>
            <DialogDescription>
              {t('Remind me once when my balance drops below the threshold')}
            </DialogDescription>
          </DialogHeader>

          <div className='space-y-3'>
            <div className='flex items-center justify-between rounded-md border px-3 py-2'>
              <span className='text-sm font-medium'>
                {t('Balance alert is on')}
              </span>
              <Switch
                aria-label={t('Low balance reminder')}
                checked={quotaWarningEnabled}
                disabled={!siteQuotaRemindEnabled}
                onCheckedChange={(checked) =>
                  onFieldChange('quota_warning_enabled', checked)
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='threshold'>{t('Quota Warning Threshold')}</Label>
              <Input
                id='threshold'
                type='number'
                className='h-9'
                value={settings.quota_warning_threshold}
                disabled={!quotaWarningEnabled}
                onChange={(e) =>
                  onFieldChange(
                    'quota_warning_threshold',
                    Number(e.target.value)
                  )
                }
                placeholder={t('Enter threshold')}
              />
              <p className='text-muted-foreground text-xs'>
                {t('Get notified when balance falls below this value')}
              </p>
            </div>
          </div>

          <DialogFooter>
            <Button onClick={() => setQuotaDialogOpen(false)}>
              {t('Done')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* 选一条还没启用的通道 */}
      <Dialog open={pickerOpen} onOpenChange={setPickerOpen}>
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>{t('Add channel')}</DialogTitle>
            <DialogDescription>
              {t('Choose a channel to enable. Its settings open right after.')}
            </DialogDescription>
          </DialogHeader>
          <div className='flex flex-col gap-2'>
            {availableMethods.map((method) => {
              const Icon = NOTIFICATION_ICONS[method.value]
              return (
                <button
                  key={method.value}
                  type='button'
                  onClick={() => enableChannel(method.value)}
                  className='hover:bg-muted/60 focus-visible:ring-ring/50 flex items-center gap-3 rounded-lg border px-3 py-2.5 text-left transition focus-visible:ring-[3px] focus-visible:outline-none'
                >
                  <Icon className='h-4 w-4 shrink-0' />
                  <span className='text-sm font-medium'>{t(method.label)}</span>
                  {siteChannelOff(method.value) ? (
                    <span className='text-destructive ml-auto text-[10px]'>
                      {t('Disabled site-wide')}
                    </span>
                  ) : null}
                </button>
              )
            })}
          </div>
          <DialogFooter>
            <Button variant='ghost' onClick={() => setPickerOpen(false)}>
              {t('Cancel')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* 单条通道的配置弹窗 */}
      <Dialog
        open={Boolean(editingMethod)}
        onOpenChange={(open) => !open && setEditingChannel(null)}
      >
        <DialogContent className='max-h-[85vh] overflow-y-auto sm:max-w-lg'>
          {editingMethod ? (
            <>
              <DialogHeader>
                <DialogTitle className='flex items-center gap-2'>
                  {(() => {
                    const Icon = NOTIFICATION_ICONS[editingMethod.value]
                    return <Icon className='h-4 w-4' />
                  })()}
                  {t(editingMethod.label)}
                </DialogTitle>
                <DialogDescription>{t('Channel settings')}</DialogDescription>
              </DialogHeader>

              <ChannelConfigFields
                method={editingMethod.value}
                settings={settings}
                onFieldChange={onFieldChange}
                smtpConfigured={smtpConfigured}
                accountEmail={accountEmail}
                notifyEmail={notifyEmail}
              />

              <DialogFooter className='sm:justify-between'>
                {editingMethod.value === 'web' ? (
                  <span className='text-muted-foreground text-xs'>
                    {t('In-app messages cannot be turned off')}
                  </span>
                ) : (
                  <Button
                    variant='ghost'
                    className='text-destructive hover:text-destructive'
                    disabled={notifyTypes.length <= 1}
                    onClick={() => disableChannel(editingMethod.value)}
                  >
                    {t('Disable this channel')}
                  </Button>
                )}
                <Button onClick={() => setEditingChannel(null)}>
                  {t('Done')}
                </Button>
              </DialogFooter>
            </>
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  )
}

type ChannelConfigFieldsProps = {
  method: NotifyType
  settings: UserSettingsForm
  onFieldChange: NotificationFieldsProps['onFieldChange']
  smtpConfigured: boolean
  accountEmail: string
  notifyEmail: string
}

/** 每条通道自己的参数；没有参数的通道（站内消息）只说明一句。 */
function ChannelConfigFields(props: ChannelConfigFieldsProps) {
  const { t } = useTranslation()
  const {
    method,
    settings,
    onFieldChange,
    smtpConfigured,
    accountEmail,
    notifyEmail,
  } = props

  if (method === 'email') {
    return (
      <div className='space-y-1.5'>
        <Label htmlFor='notifyEmail'>{t('Notification Email')}</Label>
        <Input
          id='notifyEmail'
          type='email'
          className='h-9'
          value={settings.notification_email}
          onChange={(e) => onFieldChange('notification_email', e.target.value)}
          placeholder={t('Leave empty to use the notification address')}
        />
        {notifyEmail ? (
          <p className='text-muted-foreground text-xs'>
            {t('Privacy email (LinuxDO)')}: {notifyEmail}
          </p>
        ) : null}
        {!smtpConfigured ? (
          <p className='text-xs text-amber-500'>
            {t(
              'The server has no mail sender configured, so email notifications cannot be delivered'
            )}
          </p>
        ) : accountEmail.trim() !== '' ? (
          <p className='text-muted-foreground text-xs'>
            {t('Falls back to your account email')}: {accountEmail}
          </p>
        ) : (
          <p className='text-xs text-amber-500'>
            {t(
              'Your account has no email bound; add one here or the email channel cannot send'
            )}
          </p>
        )}
      </div>
    )
  }

  if (method === 'webhook') {
    return (
      <div className='space-y-3'>
        <div className='space-y-1.5'>
          <Label htmlFor='webhookUrl'>{t('Webhook URL')}</Label>
          <Input
            id='webhookUrl'
            type='url'
            className='h-9'
            value={settings.webhook_url}
            onChange={(e) => onFieldChange('webhook_url', e.target.value)}
            placeholder={t('https://example.com/webhook')}
          />
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='webhookSecret'>{t('Webhook Secret')}</Label>
          <PasswordInput
            id='webhookSecret'
            value={settings.webhook_secret}
            onChange={(e) => onFieldChange('webhook_secret', e.target.value)}
            placeholder={t('Enter secret key')}
          />
        </div>
      </div>
    )
  }

  if (method === 'bark') {
    return (
      <div className='space-y-1.5'>
        <Label htmlFor='barkUrl'>{t('Bark Push URL')}</Label>
        <Input
          id='barkUrl'
          type='url'
          className='h-9'
          value={settings.bark_url}
          onChange={(e) => onFieldChange('bark_url', e.target.value)}
          placeholder={t('https://api.day.app/yourkey/{{title}}/{{content}}')}
        />
        <p className='text-muted-foreground text-xs'>
          {t('Template variables:')} {'{{title}}'}, {'{{content}}'}
        </p>
      </div>
    )
  }

  if (method === 'gotify') {
    return (
      <div className='space-y-3'>
        <div className='space-y-1.5'>
          <Label htmlFor='gotifyUrl'>{t('Gotify Server URL')}</Label>
          <Input
            id='gotifyUrl'
            type='url'
            className='h-9'
            value={settings.gotify_url}
            onChange={(e) => onFieldChange('gotify_url', e.target.value)}
            placeholder={t('https://gotify.example.com')}
          />
          <p className='text-muted-foreground text-xs'>
            {t('Enter the full URL of your Gotify server')}
          </p>
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='gotifyToken'>{t('Gotify Application Token')}</Label>
          <PasswordInput
            id='gotifyToken'
            value={settings.gotify_token}
            onChange={(e) => onFieldChange('gotify_token', e.target.value)}
            placeholder={t('Enter application token')}
          />
          <p className='text-muted-foreground text-xs'>
            {t('Token obtained from your Gotify application')}
          </p>
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='gotifyPriority'>{t('Message Priority')}</Label>
          <Input
            id='gotifyPriority'
            type='number'
            className='h-9'
            min='0'
            max='10'
            value={settings.gotify_priority}
            onChange={(e) =>
              onFieldChange('gotify_priority', Number(e.target.value))
            }
            placeholder='5'
          />
          <p className='text-muted-foreground text-xs'>
            {t('Priority level from 0 (lowest) to 10 (highest), default is 5')}
          </p>
        </div>
      </div>
    )
  }

  return (
    <p className='text-muted-foreground text-sm'>
      {t(
        'In-app messages need no configuration; they appear in the message window on this site.'
      )}
    </p>
  )
}
