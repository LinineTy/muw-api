// @muw-owned

import { useNavigate } from '@tanstack/react-router'
import { LayoutGrid, Settings, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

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
  const activeId = useAppInstancesStore((s) => s.activeId)
  const activate = useAppInstancesStore((s) => s.activate)
  const closeInstance = useAppInstancesStore((s) => s.close)
  const openApp = useOpenApp()
  const [drawerOpen, setDrawerOpen] = useState(false)

  useShellRouting()

  return (
    <div className='relative flex h-svh w-full overflow-hidden'>
      {/* 状态栏与 Dock 必须压在窗口层之上(z 序见 instance-store 的 Z_CAP) */}
      <aside className='relative z-[60] flex w-12 shrink-0 flex-col items-center justify-between border-r border-border/60 py-3'>
        <button
          type='button'
          onClick={() => setDrawerOpen(true)}
          aria-label={t('Apps')}
          data-testid='open-drawer'
          className='flex size-9 items-center justify-center rounded-xl hover:bg-accent'
        >
          <LayoutGrid className='size-5' />
        </button>
        <button
          type='button'
          aria-label={t('Settings')}
          onClick={() => void navigate({ to: '/system-settings' } as never)}
          className='flex size-9 items-center justify-center rounded-xl hover:bg-accent'
        >
          <Settings className='size-5' />
        </button>
      </aside>

      <main className='relative min-w-0 flex-1 overflow-hidden'>
        {instances.length === 0 && (
          <div className='flex h-full items-center justify-center'>
            <p className='text-sm text-muted-foreground'>
              {t('Open an app to get started')}
            </p>
          </div>
        )}
        {instances.map((instance) => (
          <AppWindow key={instance.id} instance={instance} />
        ))}
      </main>

      {instances.length > 0 && (
        <div className='absolute bottom-3 left-1/2 z-[60] flex max-w-[80%] -translate-x-1/2 items-center gap-1 rounded-full border border-border/60 bg-background/80 px-2 py-1.5 backdrop-blur'>
          {instances.map((instance) => (
            <button
              key={instance.id}
              type='button'
              onClick={() => activate(instance.id)}
              data-testid={`dock-${instance.appId}`}
              className={cn(
                'flex max-w-40 items-center gap-1 rounded-full px-3 py-1 text-xs transition-colors',
                instance.id === activeId && !instance.minimized
                  ? 'bg-primary text-primary-foreground'
                  : 'hover:bg-accent',
                instance.minimized && 'opacity-60'
              )}
            >
              <span className='truncate'>{t(instance.title)}</span>
              <span
                role='button'
                tabIndex={-1}
                aria-label={t('Close')}
                onClick={(event) => {
                  event.stopPropagation()
                  closeInstance(instance.id)
                }}
                className='inline-flex opacity-60 hover:opacity-100'
              >
                <X className='size-3' />
              </span>
            </button>
          ))}
        </div>
      )}

      {drawerOpen && (
        <div
          className='absolute inset-0 z-[70] bg-background/95 p-4 backdrop-blur-sm'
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
