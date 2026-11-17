// @muw-owned

import { Bell, Globe, MessageSquare, Palette } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useShellNavigate } from '@/components/layout/components/shell/open'
import { ConfigDrawer } from '@/components/config-drawer'
import { PreferencesDialog } from '@/components/layout/components/shell/preferences-dialog'
import { QuickLinksDialog } from '@/components/layout/components/shell/quick-links-dialog'
import { ThirdPartyDialog } from '@/components/layout/components/shell/third-party-dialog'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { useChatPresets } from '@/features/chat/hooks/use-chat-presets'
import {
  NotificationsDialog,
  useUserNotifications,
} from '@/features/notifications/components/notifications-dialog'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { cn } from '@/lib/utils'

type DockPanel = 'quick-links' | 'notifications' | 'third-party' | null

/** dock 格子：只有图标，方形，可点区域留够手指尺寸。 */
function dockItemClass() {
  return cn(
    'flex size-11 items-center justify-center rounded-xl',
    'text-foreground/90 hover:bg-accent/70 outline-none'
  )
}

/** 未读角标：压在图标右上角。 */
function DockBadge({ count }: { count: number }) {
  if (count <= 0) return null
  return (
    <span className='bg-destructive absolute -top-1.5 -right-1.5 flex h-3.5 min-w-3.5 items-center justify-center rounded-full px-0.5 text-[9px] leading-none font-medium text-white tabular-nums'>
      {count > 99 ? '99+' : count}
    </span>
  )
}

/**
 * 手机桌面底部的 Dock：壳的系统级入口。
 *
 * 这些入口原本收在「偏好设置」弹窗里（要先开弹窗、再点一行），摆成 dock 后一步可达。
 * 语言不在其中 —— 它是"设置里的设置"，仍在偏好设置里（从头像菜单进）。
 *
 * 只有图标、没有文字：条子按内容宽度收缩并居中（`w-fit mx-auto`），不铺满整屏；
 * 格子数量随能力变化，多到一行放不下时折行，不做横向滚动。
 */
export function MobileDock() {
  const { t } = useTranslation()
  const links = useTopNavLinks()
  const { chatPresets } = useChatPresets()
  const { data } = useUserNotifications()
  const unread = data?.unread ?? 0
  const hasThirdParty = chatPresets.some((preset) => preset.type !== 'fluent')
  const shellNavigate = useShellNavigate()
  const [panel, setPanel] = useState<DockPanel>(null)
  const [prefsOpen, setPrefsOpen] = useState(false)

  return (
    <>
      <nav
        data-testid='mobile-dock'
        aria-label={t('Preferences')}
        className='border-border/60 bg-[var(--surface-panel)] mx-auto mb-3 flex w-fit max-w-[calc(100%-1.5rem)] flex-wrap items-center justify-center gap-1 rounded-2xl border p-1.5 backdrop-blur-md'
      >
        <ConfigDrawer
          trigger={
            <button
              type='button'
              data-testid='dock-theme'
              aria-label={t('Theme Settings')}
              title={t('Theme Settings')}
              className={dockItemClass()}
            >
              <Palette className='size-5' aria-hidden='true' />
            </button>
          }
        />

        {links.length > 0 ? (
          <button
            type='button'
            data-testid='dock-quick-links'
            aria-label={t('Quick links')}
            title={t('Quick links')}
            onClick={() => setPanel('quick-links')}
            className={dockItemClass()}
          >
            <Globe className='size-5' aria-hidden='true' />
          </button>
        ) : null}

        <button
          type='button'
          data-testid='dock-notifications'
          aria-label={t('Notifications')}
          title={t('Notifications')}
          onClick={() => setPanel('notifications')}
          className={dockItemClass()}
        >
          <span className='relative flex size-5 items-center justify-center'>
            <Bell className='size-5' aria-hidden='true' />
            <DockBadge count={unread} />
          </span>
        </button>

        {hasThirdParty ? (
          <button
            type='button'
            data-testid='dock-third-party'
            aria-label={t('Third-party Integration')}
            title={t('Third-party Integration')}
            onClick={() => setPanel('third-party')}
            className={dockItemClass()}
          >
            <MessageSquare className='size-5' aria-hidden='true' />
          </button>
        ) : null}

        {/* 头像：菜单里是个人资料 / 钱包 / 偏好设置 / 退出。
            触发器里的头像是 ProfileDropdown 自己渲染的 —— 这里不要放子节点，
            放了就会把头像挤掉（Base UI 的 render 只保留一个内容来源）。 */}
        <ProfileDropdown
          contentSide='top'
          onNavigate={(path) => shellNavigate(path)}
          onOpenPreferences={() => setPrefsOpen(true)}
          trigger={
            <button
              type='button'
              data-testid='dock-profile'
              aria-label={t('Profile')}
              className={dockItemClass()}
            />
          }
        />
      </nav>

      <PreferencesDialog open={prefsOpen} onOpenChange={setPrefsOpen} />
      {panel === 'quick-links' ? (
        <QuickLinksDialog open onOpenChange={() => setPanel(null)} />
      ) : null}
      {panel === 'notifications' ? (
        <NotificationsDialog open onOpenChange={() => setPanel(null)} />
      ) : null}
      {panel === 'third-party' ? (
        <ThirdPartyDialog open onOpenChange={() => setPanel(null)} />
      ) : null}
    </>
  )
}
