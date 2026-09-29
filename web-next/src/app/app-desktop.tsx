// @muw-owned

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'

import { AppWidgetBoard } from './app-widget-board'
import { useDesktopIconsStore } from './desktop-icons'
import { getApp } from './manifest'
import { useOpenApp } from './open-app'

/**
 * 桌面：左区图标网格 + 右区小组件区。
 *
 * 与旧壳同一套度量（列 7rem / 行 6.25rem / 列缝 1 / 行缝 2），所以图标与组件卡
 * 严格对齐；图标**列优先**排（先自上而下、再排下一列），照桌面的直觉。
 *
 * 图标从抽屉右键「添加到桌面」来，这里右键可以移除；空白处右键进「整理桌面」，
 * 进去之后小组件可拖动（见 app-widget-board.tsx）。窗口是绝对定位的兄弟层，
 * 天然盖在桌面之上，所以桌面常显、最小化后自然露出。
 */
export function AppDesktop() {
  const { t } = useTranslation()
  const ids = useDesktopIconsStore((state) => state.ids)
  const removeIcon = useDesktopIconsStore((state) => state.remove)
  const [editing, setEditing] = useState(false)
  const openApp = useOpenApp()
  const apps = ids.map((id) => getApp(id)).filter((app) => app !== undefined)

  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <div
            data-os-desktop=''
            className='flex h-full w-full gap-6 py-8 pr-8 pl-6'
          >
            <div
              className='grid min-h-0 flex-1 gap-x-1 gap-y-2 overflow-auto'
              style={{
                gridAutoFlow: 'column',
                gridTemplateRows: 'repeat(auto-fill, 6.25rem)',
                gridAutoColumns: '7rem',
                justifyContent: 'start',
              }}
            >
              {apps.map((app) => (
                <ContextMenu key={app.id}>
                  <ContextMenuTrigger
                    render={
                      <button
                        type='button'
                        data-testid={`desktop-icon-${app.id}`}
                        onClick={() => openApp(app)}
                        title={t(app.title)}
                        className='group hover:bg-popover/40 focus-visible:ring-ring/40 flex w-[6.5rem] flex-col items-center gap-2 rounded-xl px-1 py-2 transition-colors outline-none focus-visible:ring-2'
                      >
                        <span
                          style={{
                            borderRadius:
                              'max(0px, calc(var(--radius) * 1.4 - 0.25rem))',
                          }}
                          className='bg-popover/55 border-border/40 group-hover:border-border/70 flex size-14 items-center justify-center border backdrop-blur-[6px] transition-transform duration-200 group-hover:scale-[1.04]'
                        >
                          <app.icon className='size-6' aria-hidden='true' />
                        </span>
                        <span className='line-clamp-2 w-full text-center text-xs leading-tight'>
                          {t(app.title)}
                        </span>
                      </button>
                    }
                  />
                  <ContextMenuContent>
                    <ContextMenuItem onClick={() => openApp(app)}>
                      {t('Open')}
                    </ContextMenuItem>
                    <ContextMenuItem onClick={() => removeIcon(app.id)}>
                      {t('Remove from desktop')}
                    </ContextMenuItem>
                  </ContextMenuContent>
                </ContextMenu>
              ))}
              {apps.length === 0 && (
                <p className='text-muted-foreground col-span-full max-w-xs py-2 text-xs leading-relaxed'>
                  {t('Right-click an app in the drawer to add it here')}
                </p>
              )}
            </div>

            <AppWidgetBoard editing={editing} />
          </div>
        }
      />
      <ContextMenuContent>
        <ContextMenuItem onClick={() => setEditing((value) => !value)}>
          {editing ? t('Finish arranging') : t('Arrange desktop')}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  )
}
