// @muw-owned

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AppDock } from './app-dock'
import { AppDrawer } from './app-drawer'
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
  const { t } = useTranslation()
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
        {instances.length === 0 && (
          <div className='flex h-full items-center justify-center'>
            <p className='text-muted-foreground text-sm'>
              {t('Open an app to get started')}
            </p>
          </div>
        )}
        {instances.map((instance) => (
          <AppWindow key={instance.id} instance={instance} />
        ))}
      </main>

      {instances.length > 0 && <AppDock />}

      {drawerOpen && (
        <div
          className='bg-background/95 absolute inset-0 z-[70] p-4 backdrop-blur-sm'
          onClick={() => setDrawerOpen(false)}
          data-testid='app-drawer-overlay'
        >
          <div
            className='mx-auto h-full max-w-3xl'
            onClick={(event) => event.stopPropagation()}
          >
            <AppDrawer
              onOpenApp={(app) => {
                openApp(app)
                setDrawerOpen(false)
              }}
            />
          </div>
        </div>
      )}
    </div>
  )
}
