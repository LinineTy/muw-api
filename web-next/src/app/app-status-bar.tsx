// @muw-owned

import {
  Bell,
  Component,
  Globe,
  House,
  MessageSquare,
  Search as SearchIcon,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfigDrawer } from '@/components/config-drawer'
import { LanguageSwitcher } from '@/components/language-switcher'
import {
  FAB_BALL_SM,
  FAB_ICON_SM,
} from '@/components/layout/components/shell/fab-style'
import { useShellNavigate } from '@/components/layout/components/shell/open'
import { PreferencesDialog } from '@/components/layout/components/shell/preferences-dialog'
import { QuickLinksDialog } from '@/components/layout/components/shell/quick-links-dialog'
import { ThirdPartyDialog } from '@/components/layout/components/shell/third-party-dialog'
import { SystemBrand } from '@/components/layout/components/system-brand'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { useDirection } from '@/context/direction-provider'
import { useSearch } from '@/context/search-context'
import { useChatPresets } from '@/features/chat/hooks/use-chat-presets'
import {
  NotificationsDialog,
  useUserNotifications,
} from '@/features/notifications/components/notifications-dialog'
import { useTopNavLinks } from '@/hooks/use-top-nav-links'
import { cn } from '@/lib/utils'

/**
 * 状态栏（桌面 / 平板）：只放全局入口，不承载功能导航。
 *
 * 球体沿用同一套配方（`FAB_BALL_SM`）：
 *   上端 = 品牌（点去站点首页）
 *   下端 = [ 应用抽屉 · 快速导航 · 消息 · 偏好设置 · 第三方接入 ]
 *          ──────
 *          [ 语言 · 主题 · 头像 · 设置 ]
 *
 * 「抽屉」是功能入口（应用清单）；
 * 其余球复用通用组件 —— 它们的跳转统一走 `window.__shellOpenWindow`，
 * 由 `useShellBridge()` 接到壳的实例列表上。
 */
export function AppStatusBar(props: { onOpenApps: () => void }) {
  const { dir } = useDirection()
  const side: 'left' | 'right' = dir === 'rtl' ? 'left' : 'right'
  const shellNavigate = useShellNavigate()
  const { t } = useTranslation()

  return (
    <nav
      aria-label={t('Status bar')}
      data-slot='app-status-bar'
      className='border-border/60 layer-sidebar relative flex w-12 shrink-0 flex-col items-center justify-between border-r py-3'
    >
      <div className='flex flex-col items-center gap-1'>
        <SystemBrand variant='icon' />
        <button
          type='button'
          aria-label={t('Apps')}
          title={t('Apps')}
          data-testid='open-drawer'
          onClick={props.onOpenApps}
          className={FAB_BALL_SM}
        >
          <House className={FAB_ICON_SM} aria-hidden='true' />
        </button>
      </div>

      <div className='flex flex-col items-center'>
        <div className='flex flex-col items-center gap-0.5'>
          <SearchBall />
          <QuickLinksBall />
          <NotificationsBall />
          <PreferencesBall />
          <ThirdPartyBall />
        </div>

        <span className='bg-border/60 my-1.5 h-px w-6' aria-hidden='true' />

        <div className='flex flex-col items-center gap-0.5'>
          <LanguageSwitcher
            contentSide={side}
            contentAlign='center'
            trigger={
              <button
                type='button'
                aria-label={t('Change language')}
                title={t('Change language')}
                className={FAB_BALL_SM}
              />
            }
          />
          <ConfigDrawer
            trigger={
              <button
                type='button'
                aria-label={t('Open theme settings')}
                title={t('Open theme settings')}
                className={FAB_BALL_SM}
              />
            }
          />
          <ProfileDropdown
            contentSide={side}
            contentAlign='center'
            onNavigate={(path) => shellNavigate(path)}
            trigger={
              <button
                type='button'
                aria-label={t('Profile')}
                title={t('Profile')}
                className={FAB_BALL_SM}
              />
            }
          />
        </div>
      </div>
    </nav>
  )
}

/** 搜索：⌘K 之外的可见入口，打开命令面板（页面 + 设置项） */
function SearchBall() {
  const { t } = useTranslation()
  const { setOpen } = useSearch()

  return (
    <button
      type='button'
      aria-label={t('Search')}
      title={t('Search')}
      data-testid='open-search'
      onClick={() => setOpen(true)}
      className={FAB_BALL_SM}
    >
      <SearchIcon className={FAB_ICON_SM} aria-hidden='true' />
    </button>
  )
}

/** 快速导航：打开弹窗列管理端配置的顶栏链接 */
function QuickLinksBall() {
  const { t } = useTranslation()
  const links = useTopNavLinks()
  const [open, setOpen] = useState(false)

  if (links.length === 0) return null

  return (
    <>
      <button
        type='button'
        aria-label={t('Quick links')}
        title={t('Quick links')}
        data-state={open ? 'open' : 'closed'}
        onClick={() => setOpen(true)}
        className={FAB_BALL_SM}
      >
        <Globe className={FAB_ICON_SM} aria-hidden='true' />
      </button>
      <QuickLinksDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

/** 消息：站内消息弹窗（带未读角标；仅管理员会收到，非管理员不渲染） */
function NotificationsBall() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const { data } = useUserNotifications()
  const unread = data?.unread ?? 0

  return (
    <>
      <button
        type='button'
        aria-label={t('Notifications')}
        title={t('Notifications')}
        data-state={open ? 'open' : 'closed'}
        onClick={() => setOpen(true)}
        className={cn(FAB_BALL_SM, 'relative')}
      >
        <Bell className={FAB_ICON_SM} aria-hidden='true' />
        {unread > 0 && (
          <span
            data-testid='notifications-unread-badge'
            className='bg-destructive absolute top-0.5 right-0.5 flex h-3.5 min-w-3.5 items-center justify-center rounded-full px-0.5 text-[9px] leading-none font-medium text-white tabular-nums'
          >
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </button>
      <NotificationsDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

/** 偏好设置：桌面组件显隐 + 鲸鱼挂件 */
function PreferencesBall() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <>
      <button
        type='button'
        aria-label={t('Preferences')}
        title={t('Preferences')}
        data-state={open ? 'open' : 'closed'}
        onClick={() => setOpen(true)}
        className={FAB_BALL_SM}
      >
        <Component className={FAB_ICON_SM} aria-hidden='true' />
      </button>
      <PreferencesDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

/** 第三方接入：列对话客户端（没有可见预设时不渲染） */
function ThirdPartyBall() {
  const { t } = useTranslation()
  const { chatPresets } = useChatPresets()
  const [open, setOpen] = useState(false)
  const hasVisiblePresets = chatPresets.some(
    (preset) => preset.type !== 'fluent'
  )

  if (!hasVisiblePresets) return null

  return (
    <>
      <button
        type='button'
        aria-label={t('Third-party Integration')}
        title={t('Third-party Integration')}
        data-state={open ? 'open' : 'closed'}
        onClick={() => setOpen(true)}
        className={FAB_BALL_SM}
      >
        <MessageSquare className={FAB_ICON_SM} aria-hidden='true' />
      </button>
      <ThirdPartyDialog open={open} onOpenChange={setOpen} />
    </>
  )
}
