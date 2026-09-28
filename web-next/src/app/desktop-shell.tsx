// @muw-owned

import { useNavigate } from '@tanstack/react-router'
import { LayoutGrid, Settings } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AppDock } from './app-dock'
import { AppDrawer } from './app-drawer'
import { AppWindow } from './app-window'
import { useAppInstancesStore } from './instance-store'
import { useOpenApp } from './open-app'
import { useShellRouting } from './use-shell-routing'

/**
 * 桌面 / 平板外壳：状态栏 + 窗口区 + Dock。
 *
 * 状态栏只放全局入口（抽屉、设置），不承载功能导航；功能以「应用」为单位
 * 从抽屉打开，同一个应用再次打开时切回既有实例。
 */
export function DesktopShell() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const instances = useAppInstancesStore((s) => s.instances)
  const openApp = useOpenApp()
  const [drawerOpen, setDrawerOpen] = useState(false)

  useShellRouting()

  return (
    <div className='relative flex h-svh w-full overflow-hidden'>
      {/* 状态栏与 Dock 必须压在窗口层之上(z 序见 instance-store 的 Z_CAP) */}
      <aside className='border-border/60 relative z-[60] flex w-12 shrink-0 flex-col items-center justify-between border-r py-3'>
        <button
          type='button'
          onClick={() => setDrawerOpen(true)}
          aria-label={t('Apps')}
          data-testid='open-drawer'
          className='hover:bg-accent flex size-9 items-center justify-center rounded-xl'
        >
          <LayoutGrid className='size-5' />
        </button>
        <button
          type='button'
          aria-label={t('Settings')}
          onClick={() => void navigate({ to: '/system-settings' } as never)}
          className='hover:bg-accent flex size-9 items-center justify-center rounded-xl'
        >
          <Settings className='size-5' />
        </button>
      </aside>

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
