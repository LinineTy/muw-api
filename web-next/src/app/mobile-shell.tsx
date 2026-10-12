// @muw-owned

import { LayoutGrid, Layers, X } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useOsShellNavigate } from '@/components/layout/components/os-shell/os-open'
import { OsPreferencesDialog } from '@/components/layout/components/os-shell/os-preferences-dialog'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { cn } from '@/lib/utils'

import {
  APP_DRAWER_OVERLAY_CLASS,
  APP_DRAWER_OVERLAY_TRANSITION,
  APP_DRAWER_PANEL_CLASS,
  APP_DRAWER_PANEL_TRANSITION,
  AppDrawer,
} from './app-drawer'
import { AppHost } from './app-host'
import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'
import { useOpenApp } from './open-app'
import { useShellBridge } from './shell-bridge'
import { useShellRouting } from './use-shell-routing'

/**
 * 手机外壳：状态栏横条 + 单窗口 + 最近任务。
 *
 * 一次只显示一个实例，但已打开的实例都留在树里（只切 `hidden`）—— 切换回来
 * 时页面状态、滚动位置都还在。跨应用打开走「覆盖当前」（旧实例退回最近任务，
 * 不销毁），需要时再从最近任务里捞回来。
 */
export function MobileShell() {
  const { t } = useTranslation()
  const osNavigate = useOsShellNavigate()
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const activate = useAppInstancesStore((state) => state.activate)
  const closeInstance = useAppInstancesStore((state) => state.close)
  const openApp = useOpenApp()
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [recentsOpen, setRecentsOpen] = useState(false)
  const [prefsOpen, setPrefsOpen] = useState(false)

  useShellRouting()
  useShellBridge()

  const active = instances.find((item) => item.id === activeId)
  const opened = instances.filter((item) => item.mounted)

  return (
    <div className='relative flex h-svh w-full flex-col'>
      {/* 状态栏：手机取横条形态 —— 360px 宽屏下占 6% 屏高，比竖条占 14% 屏宽划算。
          全局入口不在这儿摆球：个人因素在头像菜单里，其余（语言/主题/快速导航/
          消息/第三方接入）收在偏好设置弹窗里 */}
      <header
        data-slot='app-status-bar'
        className='border-border/60 flex h-11 shrink-0 items-center gap-1 border-b px-2'
      >
        <button
          type='button'
          aria-label={t('Apps')}
          data-testid='open-drawer'
          onClick={() => setDrawerOpen(true)}
          className='hover:bg-accent flex size-9 items-center justify-center rounded-lg'
        >
          <LayoutGrid className='size-5' />
        </button>
        <span className='min-w-0 flex-1 truncate px-1 text-sm font-medium'>
          {active ? t(active.title) : t('Apps')}
        </span>
        {opened.length > 0 && (
          <button
            type='button'
            aria-label={t('Recent tasks')}
            data-testid='open-recents'
            onClick={() => setRecentsOpen(true)}
            className='hover:bg-accent flex size-9 items-center justify-center rounded-lg'
          >
            <Layers className='size-5' />
          </button>
        )}
        <ProfileDropdown
          contentAlign='end'
          onNavigate={(path) => osNavigate(path)}
          onOpenPreferences={() => setPrefsOpen(true)}
          trigger={
            <button
              type='button'
              aria-label={t('Profile')}
              data-testid='open-profile'
              className='hover:bg-accent flex size-9 items-center justify-center rounded-lg'
            />
          }
        />
      </header>

      <main className='relative min-h-0 flex-1 overflow-hidden'>
        {opened.length === 0 && (
          <div className='flex h-full items-center justify-center px-6'>
            <p
              data-slot='shell-empty-hint'
              className='text-muted-foreground text-center text-sm'
            >
              {t('Open an app to get started')}
            </p>
          </div>
        )}
        {opened.map((instance) => (
          <div
            key={instance.id}
            hidden={instance.id !== activeId}
            data-testid={`app-window-${instance.appId}`}
            className='absolute inset-0'
          >
            <AppHost instance={instance} />
          </div>
        ))}
      </main>

      {/* 最近任务：与应用抽屉同一套动效与面板（自下而上升起），内容换成卡片网格 */}
      <AnimatePresence>
        {recentsOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={APP_DRAWER_OVERLAY_TRANSITION}
            data-shell-surface='overlay'
            className={APP_DRAWER_OVERLAY_CLASS}
            onClick={() => setRecentsOpen(false)}
            data-testid='recents-overlay'
          >
            <motion.div
              data-slot='recents-panel'
              initial={{ y: '100%', opacity: 0 }}
              animate={{ y: 0, opacity: 1 }}
              exit={{ y: '100%', opacity: 0 }}
              transition={{
                ...APP_DRAWER_PANEL_TRANSITION,
                opacity: { duration: 0.5, ease: 'easeOut' },
              }}
              data-shell-surface='sheet'
              className={cn(
                // 与窗口/卡片同一档底色（--surface-panel）：短面板浮在正在用的页面上
                APP_DRAWER_PANEL_CLASS,
                'flex h-auto max-h-[72%] flex-col'
              )}
              onClick={(event) => event.stopPropagation()}
            >
              <div className='flex items-center justify-between gap-2 px-4 pt-3 pb-2'>
                <span className='text-sm font-medium'>{t('Recent tasks')}</span>
                <button
                  type='button'
                  aria-label={t('Close')}
                  data-testid='close-recents'
                  onClick={() => setRecentsOpen(false)}
                  className='text-muted-foreground hover:text-foreground hover:bg-accent flex size-8 items-center justify-center rounded-lg'
                >
                  <X className='size-4' />
                </button>
              </div>

              <div className='min-h-0 flex-1 overflow-y-auto px-4 pb-4'>
                <div className='grid grid-cols-2 gap-2'>
                  {instances.map((instance, index) => {
                    const Icon = getApp(instance.appId)?.icon
                    return (
                      <motion.div
                        key={instance.id}
                        initial={{ opacity: 0, y: 10 }}
                        animate={{ opacity: 1, y: 0 }}
                        transition={{ delay: 0.04 * index, duration: 0.2 }}
                        className={cn(
                          'relative rounded-xl border',
                          instance.id === activeId
                            ? 'border-primary/40 bg-accent'
                            : 'border-border/60 bg-[var(--surface-panel)] hover:bg-accent/60'
                        )}
                      >
                        <button
                          type='button'
                          data-testid={`recent-${instance.appId}`}
                          onClick={() => {
                            activate(instance.id)
                            setRecentsOpen(false)
                          }}
                          className='flex w-full flex-col items-start gap-2 p-3 pr-9 text-left'
                        >
                          <span className='bg-muted flex size-10 items-center justify-center rounded-xl'>
                            {Icon ? (
                              <Icon className='size-5' aria-hidden='true' />
                            ) : null}
                          </span>
                          <span className='w-full truncate text-sm'>
                            {t(instance.title)}
                          </span>
                        </button>
                        <button
                          type='button'
                          aria-label={t('Close')}
                          onClick={() => closeInstance(instance.id)}
                          className='text-muted-foreground hover:text-foreground hover:bg-background absolute top-2 right-2 flex size-7 items-center justify-center rounded-lg'
                        >
                          <X className='size-4' />
                        </button>
                      </motion.div>
                    )
                  })}
                </div>
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      <AnimatePresence>
        {drawerOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={APP_DRAWER_OVERLAY_TRANSITION}
            data-shell-surface='overlay'
            className={APP_DRAWER_OVERLAY_CLASS}
            onClick={() => setDrawerOpen(false)}
            data-testid='app-drawer-overlay'
          >
            <motion.div
              data-slot='app-drawer-panel'
              initial={{ y: '100%', opacity: 0 }}
              animate={{ y: 0, opacity: 1 }}
              exit={{ y: '100%', opacity: 0 }}
              transition={{
                ...APP_DRAWER_PANEL_TRANSITION,
                opacity: { duration: 0.5, ease: 'easeOut' },
              }}
              data-shell-surface='drawer'
              className={APP_DRAWER_PANEL_CLASS}
              onClick={(event) => event.stopPropagation()}
            >
              <AppDrawer
                onOpenApp={(app) => {
                  openApp(app)
                  setDrawerOpen(false)
                }}
              />
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      <OsPreferencesDialog open={prefsOpen} onOpenChange={setPrefsOpen} />
    </div>
  )
}
