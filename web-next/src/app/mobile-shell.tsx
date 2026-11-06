// @muw-owned

import { HeartPulse, House, Layers, LayoutGrid, X } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useShellNavigate } from '@/components/layout/components/shell/open'
import { PreferencesDialog } from '@/components/layout/components/shell/preferences-dialog'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { getModelHealth } from '@/features/model-health/api'
import { summarizeModelHealth } from '@/features/model-health/lib/summary'
import { cn } from '@/lib/utils'

import {
  APP_DRAWER_OVERLAY_CLASS,
  APP_DRAWER_OVERLAY_TRANSITION,
  APP_DRAWER_PANEL_CLASS,
  APP_DRAWER_PANEL_TRANSITION,
  AppDrawer,
} from './app-drawer'
import { AppHost } from './app-host'
import { MobileHome } from './mobile-home'
import { useCloseGuard } from './use-close-guard'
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
/** 健康度的取色档（与桌面壳那个健康组件同一套档位） */
function healthTone(value: number | null) {
  if (value === null) return 'text-muted-foreground'
  if (value >= 99) return 'text-primary'
  if (value >= 90) return 'text-amber-500'
  return 'text-destructive'
}

/**
 * 状态栏里的模型健康胶囊（图标 + 百分比）。
 *
 * 口径与桌面壳那个健康组件、以及健康页顶部汇总卡**完全同一份**：成功率取
 * `summarizeModelHealth`，queryKey 也一致（['model-health', 1, false]）——
 * 三个地方互相命中同一份缓存，也保证"健康度"不会一处一个样。
 * 没样本时显示 `—`（不显示假的 100%）。
 */
function ModelHealthPill() {
  const { t } = useTranslation()
  const shellNavigate = useShellNavigate()

  const { data } = useQuery({
    queryKey: ['model-health', 1, false],
    queryFn: () => getModelHealth({ days: 1 }),
    retry: false,
    staleTime: 60000,
    refetchInterval: 120000,
  })

  const rows = data?.data ?? []
  const value =
    rows.length > 0
      ? Math.max(0, Math.min(100, summarizeModelHealth(rows).successRate))
      : null
  const tone = healthTone(value)

  return (
    <button
      type='button'
      aria-label={t('Model Health')}
      title={t('Model Health')}
      onClick={() => shellNavigate('/model-health')}
      className='border-border/60 hover:bg-accent flex h-7 shrink-0 items-center gap-1 rounded-full border px-2'
    >
      <HeartPulse className={cn('size-3.5', tone)} aria-hidden='true' />
      <span className='text-xs font-medium tabular-nums'>
        {value === null ? '—' : `${Math.round(value)}%`}
      </span>
    </button>
  )
}

export function MobileShell() {
  const { t } = useTranslation()
  const shellNavigate = useShellNavigate()
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const activate = useAppInstancesStore((state) => state.activate)
  const { requestClose, requestCloseAll, closeConfirm } = useCloseGuard()
  const openApp = useOpenApp()
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [recentsOpen, setRecentsOpen] = useState(false)
  const [prefsOpen, setPrefsOpen] = useState(false)
  // 主页：一屏图标网格。没有打开的应用时它天然是背景，所以只在"主动回主页"时置位。
  const [homeOpen, setHomeOpen] = useState(false)
  const [arranging, setArranging] = useState(false)

  useShellRouting()
  useShellBridge()

  const active = instances.find((item) => item.id === activeId)
  const opened = instances.filter((item) => item.mounted)
  const atHome = homeOpen || opened.length === 0
  // 标题栏：主页 / 当前应用 / 抽屉兜底。写成顺序 if，别用嵌套三元。
  let title = t('Apps')
  if (active) title = t(active.title)
  if (atHome) title = t('Home')

  return (
    <div className='relative flex h-svh w-full flex-col'>
      {/* 状态栏：手机取横条形态 —— 360px 宽屏下占 6% 屏高，比竖条占 14% 屏宽划算。
          全局入口不在这儿摆球：个人因素在头像菜单里，其余（语言/主题/快速导航/
          消息/第三方接入）收在偏好设置弹窗里 */}
      {/* 条子三段：左边导航（主页 / 多任务 / 抽屉），中间标题绝对居中，
          右边操作（完成 / 健康度 / 头像）。标题用绝对定位居中，两侧宽度不同也不会偏。 */}
      <header
        data-slot='app-status-bar'
        className='border-border/60 relative flex h-11 shrink-0 items-center gap-1 border-b px-2'
      >
        <div className='z-10 flex items-center gap-1'>
          {!atHome && (
            <button
              type='button'
              aria-label={t('Home')}
              data-testid='back-home'
              onClick={() => {
                setHomeOpen(true)
                setArranging(false)
              }}
              className='hover:bg-accent flex size-9 items-center justify-center rounded-lg'
            >
              <House className='size-5' />
            </button>
          )}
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
          <button
            type='button'
            aria-label={t('Apps')}
            data-testid='open-drawer'
            onClick={() => setDrawerOpen(true)}
            className='hover:bg-accent flex size-9 items-center justify-center rounded-lg'
          >
            <LayoutGrid className='size-5' />
          </button>
        </div>
        <span
          data-slot='app-status-title'
          className='pointer-events-none absolute inset-x-16 truncate text-center text-sm font-medium'
        >
          {title}
        </span>
        <div className='z-10 ml-auto flex items-center gap-1'>
          <ModelHealthPill />
          <ProfileDropdown
            contentAlign='end'
            onNavigate={(path) => shellNavigate(path)}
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
        </div>
      </header>

      <main className='relative min-h-0 flex-1 overflow-hidden'>
        {atHome && (
          <div className='absolute inset-0'>
            <MobileHome
              arranging={arranging}
              onArrangeChange={setArranging}
              onOpenApp={(app) => {
                openApp(app)
                setHomeOpen(false)
                setArranging(false)
              }}
              onOpenDrawer={() => setDrawerOpen(true)}
            />
          </div>
        )}
        {opened.map((instance) => (
          <div
            key={instance.id}
            hidden={atHome || instance.id !== activeId}
            data-testid={`app-window-${instance.appId}`}
            data-shell-surface='canvas'
            className='bg-[var(--surface-canvas)] absolute inset-0'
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
              exit={{ y: '100%' }}
              transition={{
                ...APP_DRAWER_PANEL_TRANSITION,
                opacity: { duration: 0.5, ease: 'easeOut' },
              }}
              data-shell-surface='sheet'
              className={cn(
                // 与抽屉同一块面板（同底色、同高度），切换时不会忽大忽小
                APP_DRAWER_PANEL_CLASS,
                'flex flex-col'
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
                          onClick={() => requestClose(instance.id)}
                          className='text-muted-foreground hover:text-foreground hover:bg-background absolute top-2 right-2 flex size-7 items-center justify-center rounded-lg'
                        >
                          <X className='size-4' />
                        </button>
                      </motion.div>
                    )
                  })}
                </div>
              </div>
              <div className='border-border/60 flex shrink-0 items-center border-t px-4 py-3'>
                <button
                  type='button'
                  data-testid='close-all-recents'
                  onClick={() => {
                    requestCloseAll()
                    setRecentsOpen(false)
                  }}
                  className='text-destructive hover:bg-accent w-full rounded-lg px-3 py-2 text-sm font-medium'
                >
                  {t('Close all windows')}
                </button>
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
              exit={{ y: '100%' }}
              transition={{
                ...APP_DRAWER_PANEL_TRANSITION,
                opacity: { duration: 0.5, ease: 'easeOut' },
              }}
              data-shell-surface='drawer'
              className={APP_DRAWER_PANEL_CLASS}
              onClick={(event) => event.stopPropagation()}
            >
              <AppDrawer
                selectionMode={arranging}
                onOpenApp={(app) => {
                  openApp(app)
                  setDrawerOpen(false)
                  setHomeOpen(false)
                  setArranging(false)
                }}
              />
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      <PreferencesDialog open={prefsOpen} onOpenChange={setPrefsOpen} />
      {closeConfirm}
    </div>
  )
}
