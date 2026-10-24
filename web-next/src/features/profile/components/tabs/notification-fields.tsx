// @muw-owned
/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Bell, Mail, MessageSquareText, Server, Webhook } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useStatus } from '@/hooks/use-status'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  PolicyBadge,
  PREFERENCE_KEY_UPSTREAM_NOTIFY,
  usePreferencePolicy,
} from '../preference-policy'
import { NOTIFICATION_METHODS } from '../../constants'
import type { UserSettingsForm } from '../../lib/user-settings'
import type { NotifyType, UserProfile } from '../../types'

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
  // 「通知邮箱」留空时回落到账户邮箱；账户本身没绑邮箱，这条通道就是发不出去的
  const accountEmail = useAuthStore((state) => state.auth.user?.email) ?? ''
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

  return (
    <div className='space-y-4 @md/content:space-y-6'>
      {/* 按通知类型开关：余额提醒对所有人，渠道 / 上游更新只对管理员 */}
      <div className='space-y-3'>
        <div className='space-y-0.5'>
          <Label>{t('Notifications to receive')}</Label>
        </div>

        <div className='flex items-start justify-between gap-4'>
          <div className='space-y-0.5'>
            <Label htmlFor='quotaWarningEnabled' className='font-medium'>
              {t('Low balance reminder')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t('Remind me once when my balance drops below the threshold')}
            </p>
            {!siteQuotaRemindEnabled && (
              <p className='text-xs text-amber-500'>
                {t('No notifications are available to you right now')}
              </p>
            )}
          </div>
          <Switch
            id='quotaWarningEnabled'
            aria-label={t('Low balance reminder')}
            checked={quotaWarningEnabled}
            onCheckedChange={(checked) =>
              onFieldChange('quota_warning_enabled', checked)
            }
          />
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

      {/* Notification Type */}
      <div className='space-y-2.5'>
        <Label>{t('Notification Method')}</Label>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Select one or more channels; every selected channel receives the same message'
          )}
        </p>
        <ToggleGroup
          value={notifyTypes}
          onValueChange={(value) => {
            const next = value as NotifyType[]
            // 至少保留一条通道（后端要求非空）：全取消时维持原选择
            if (next.length === 0) return
            onFieldChange('notify_types', next)
            // 历史单选字段跟着第一项走，旧前端/旧接口仍能读到合理值
            onFieldChange('notify_type', next[0])
          }}
          aria-label={t('Notification Method')}
          variant='outline'
          size='lg'
          spacing={2}
          className='grid w-full grid-cols-2 gap-2 @md/content:grid-cols-5 @md/content:gap-3'
        >
          {NOTIFICATION_METHODS.map((method) => {
            const Icon = NOTIFICATION_ICONS[method.value]
            // 该通道的地址/令牌是否已经填了：邮箱留空表示用账户邮箱，算已配置
            const configured =
              method.value === 'email'
                ? smtpConfigured &&
                  (settings.notification_email.trim() !== '' ||
                    accountEmail.trim() !== '')
                : method.value === 'webhook'
                  ? settings.webhook_url.trim() !== ''
                  : method.value === 'bark'
                    ? settings.bark_url.trim() !== ''
                    : method.value === 'gotify'
                      ? settings.gotify_url.trim() !== '' &&
                        settings.gotify_token.trim() !== ''
                      : true
            const missing = has(method.value) && !configured
            return (
              <ToggleGroupItem
                key={method.value}
                value={method.value}
                className='h-auto min-h-14 w-full flex-col gap-1.5 px-3 py-3 @md/content:min-h-16'
              >
                <Icon className='h-4 w-4 @md/content:h-5 @md/content:w-5' />
                <span className='max-w-full truncate text-xs font-medium @md/content:text-sm'>
                  {t(method.label)}
                </span>
                <span
                  className={cn(
                    'text-[10px] leading-none',
                    missing
                      ? 'text-amber-500'
                      : configured
                        ? 'text-muted-foreground/70'
                        : 'text-muted-foreground/50'
                  )}
                >
                  {configured ? t('Configured') : t('Not configured')}
                </span>
              </ToggleGroupItem>
            )
          })}
        </ToggleGroup>
      </div>

      {/* Warning Threshold */}
      {quotaWarningEnabled && (
        <div className='space-y-1.5'>
          <Label htmlFor='threshold'>{t('Quota Warning Threshold')}</Label>
          <Input
            id='threshold'
            type='number'
            className='h-9'
            value={settings.quota_warning_threshold}
            onChange={(e) =>
              onFieldChange('quota_warning_threshold', Number(e.target.value))
            }
            placeholder={t('Enter threshold')}
          />
          <p className='text-muted-foreground text-xs'>
            {t('Get notified when balance falls below this value')}
          </p>
        </div>
      )}

      {/* Email Settings */}
      {has('email') && (
        <div className='space-y-1.5'>
          <Label htmlFor='notifyEmail'>{t('Notification Email')}</Label>
          <Input
            id='notifyEmail'
            type='email'
            className='h-9'
            value={settings.notification_email}
            onChange={(e) =>
              onFieldChange('notification_email', e.target.value)
            }
            placeholder={t('Leave empty to use account email')}
          />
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
      )}

      {/* Webhook Settings */}
      {has('webhook') && (
        <>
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
        </>
      )}

      {/* Bark Settings */}
      {has('bark') && (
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
      )}

      {/* Gotify Settings */}
      {has('gotify') && (
        <>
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
              {t(
                'Priority level from 0 (lowest) to 10 (highest), default is 5'
              )}
            </p>
          </div>
          <div className='surface-tint-50 rounded-lg border p-3 @md/content:p-4'>
            <h5 className='mb-1.5 text-sm font-medium @md/content:mb-2'>
              {t('Setup Instructions')}
            </h5>
            <ol className='text-muted-foreground space-y-1 text-xs'>
              <li>{t('1. Create an application in your Gotify server')}</li>
              <li>{t('2. Copy the application token')}</li>
              <li>{t('3. Enter your Gotify server URL and token above')}</li>
            </ol>
            <p className='text-muted-foreground mt-3 text-xs'>
              {t('Learn more:')}{' '}
              <a
                href='https://gotify.net/'
                target='_blank'
                rel='noopener noreferrer'
                className='text-primary underline underline-offset-4'
              >
                {t('Gotify Documentation')}
              </a>
            </p>
          </div>
        </>
      )}
    </div>
  )
}
