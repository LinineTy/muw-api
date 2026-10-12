// @muw-owned

import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'

import { OsWhale } from '@/components/layout/components/os-shell/os-whale'
import { cn } from '@/lib/utils'

import { AppDesktop } from './app-desktop'
import { AppDock } from './app-dock'
import {
  APP_DRAWER_OVERLAY_CLASS,
  APP_DRAWER_OVERLAY_TRANSITION,
  APP_DRAWER_PANEL_CLASS,
  APP_DRAWER_PANEL_TRANSITION,
  AppDrawer,
} from './app-drawer'
import { AppStatusBar } from './app-status-bar'
import { AppWindow } from './app-window'
import { useAppInstancesStore } from './instance-store'
import { useOpenApp } from './open-app'
import { useShellBridge } from './shell-bridge'
import { useShellRouting } from './use-shell-routing'

/**
 * 桌面 / 平板外壳：状态栏 + 窗口区 + Dock。
 *
 * 状态栏只放全局入口（品牌、抽屉、快速导航、消息、偏好设置、第三方接入、
 * 语言、主题、头像、设置），不承载功能导航；功能以「应用」为单位从抽屉打开，
 * 同一个应用再次打开时切回既有实例。
 */
export function DesktopShell() {
  const instances = useAppInstancesStore((s) => s.instances)
  const openApp = useOpenApp()
  const [drawerOpen, setDrawerOpen] = useState(false)

  useShellRouting()
  useShellBridge()

  return (
    <div className='relative flex h-svh w-full overflow-hidden'>
      {/* 状态栏与 Dock 必须压在窗口层之上(z 序见 instance-store 的 Z_CAP) */}
      <AppStatusBar onOpenApps={() => setDrawerOpen(true)} />

      <main className='relative min-w-0 flex-1 overflow-hidden'>
        <AppDesktop />
        {instances.map((instance) => (
          <AppWindow key={instance.id} instance={instance} />
        ))}
      </main>

      {instances.length > 0 && <AppDock />}

      <OsWhale />

      <AnimatePresence>
        {drawerOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={APP_DRAWER_OVERLAY_TRANSITION}
            data-shell-surface='overlay'
            className={cn(APP_DRAWER_OVERLAY_CLASS, 'px-4')}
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
              className={cn(APP_DRAWER_PANEL_CLASS, 'mx-auto w-full max-w-3xl')}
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
    </div>
  )
}
