// @muw-owned
/* eslint-disable react-refresh/only-export-components -- 组件与它的常量/类型同文件是项目既有惯例 */

import { Check, Plus, Search } from 'lucide-react'
import type { Transition } from 'motion/react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { Input } from '@/components/ui/input'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  INDEX_LETTERS,
  indexLetter,
  sortForIndex,
  usedLetters,
} from './app-index'
import { useDesktopIconsStore } from './desktop-icons'
import type { AppEntry, AppScope } from './types'
import { useVisibleApps } from './use-visible-apps'

const DRAWER_EASE: [number, number, number, number] = [0.16, 1, 0.3, 1]

/** 抽屉遮罩淡入淡出。 */
export const APP_DRAWER_OVERLAY_TRANSITION: Transition = {
  duration: 0.2,
  ease: DRAWER_EASE,
}

/** 抽屉面板：自下而上升起，关闭反向下沉。 */
export const APP_DRAWER_PANEL_TRANSITION: Transition = {
  duration: 0.3,
  ease: DRAWER_EASE,
}

/** 抽屉遮罩：铺满壳层、底对齐；桌面壳另加左右留边（`px-4`）。 */
export const APP_DRAWER_OVERLAY_CLASS =
  'bg-black/10 absolute inset-0 layer-dock flex flex-col justify-end'

/** 抽屉面板外观：高度、顶角圆角、底色只写在这里，桌面壳与手机壳共用。 */
export const APP_DRAWER_PANEL_CLASS =
  'bg-[var(--surface-panel)] ring-foreground/10 h-[88%] overflow-hidden rounded-t-2xl ring-1'

/**
 * 应用抽屉：顶部 tab（仅管理员）+ 平铺图标网格 + 右侧 A-Z 索引条 + 底部搜索。
 *
 * - 网格**平铺**，不按首字母分段（A-Z 条只是跳转索引）
 * - A-Z 条固定 26 个拉丁字母，中文标题按拼音首字母归位（见 `app-index.ts`）
 * - 普通用户没有顶部 tab；管理员用它在「应用 / 管理」两片图标间切换，
 *   切换时搜索与 A-Z 照旧共用、不消失
 * - 搜索只搜应用名，也只搜当前所在的视图
 */
export function AppDrawer(props: {
  onOpenApp: (app: AppEntry) => void
  /**
   * 选择桌面图标模式（手机整理主页时用）：点图标 = 加入 / 移出桌面，
   * 而不是打开应用。手机上没有右键菜单，靠这个模式补齐「添加 / 移除」。
   */
  selectionMode?: boolean
}) {
  const { t, i18n } = useTranslation()
  const [scope, setScope] = useState<AppScope>('user')
  const [query, setQuery] = useState('')
  const listRef = useRef<HTMLDivElement>(null)
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = (userRole ?? 0) >= ROLE.ADMIN

  const userApps = useVisibleApps('user')
  const adminApps = useVisibleApps('admin')
  const apps = scope === 'admin' ? adminApps : userApps
  const desktopIcons = useDesktopIconsStore((s) => s.ids)
  const addIcon = useDesktopIconsStore((s) => s.add)
  const removeIcon = useDesktopIconsStore((s) => s.remove)

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    if (!keyword) return apps
    return apps.filter((app) => t(app.title).toLowerCase().includes(keyword))
  }, [apps, query, t])

  const sorted = useMemo(
    () => sortForIndex(filtered, (app) => t(app.title), i18n.language),
    [filtered, t, i18n.language]
  )

  /** 平铺的网格里，每个字母第一次出现的那块图标挂 `data-letter`，供 A-Z 跳转 */
  const tiles = useMemo(() => {
    let previous = ''
    return sorted.map((app) => {
      const letter = indexLetter(t(app.title))
      const anchor = letter === previous ? undefined : letter
      previous = letter
      return { app, anchor }
    })
  }, [sorted, t])

  const available = useMemo(
    () => new Set(usedLetters(sorted, (app) => t(app.title))),
    [sorted, t]
  )

  const scrollToLetter = (letter: string) => {
    const target = listRef.current?.querySelector<HTMLElement>(
      `[data-letter="${letter}"]`
    )
    target?.scrollIntoView({ block: 'start', behavior: 'smooth' })
  }

  return (
    <div className='flex h-full min-h-0 flex-col'>
      {/* 顶部一行：左边是 tab（仅管理员，切「应用 / 管理」两片图标），
          右边是设置（齿轮）—— 位置照参考图右上角那颗 */}
      <div className='border-border/60 flex items-center gap-1 border-b px-3 pt-3'>
        {isAdmin && (
          <div
            role='tablist'
            data-testid='app-drawer-tabs'
            className='flex items-center gap-1'
          >
            {(['user', 'admin'] as const).map((value) => (
              <button
                key={value}
                type='button'
                role='tab'
                aria-selected={scope === value}
                onClick={() => setScope(value)}
                data-testid={`app-drawer-tab-${value}`}
                className={cn(
                  'relative px-3 py-2 text-sm transition-colors',
                  scope === value
                    ? 'text-foreground font-medium'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {value === 'user' ? t('Apps') : t('Admin')}
                {scope === value && (
                  <span className='bg-primary absolute inset-x-3 bottom-0 h-0.5 rounded-full' />
                )}
              </button>
            ))}
          </div>
        )}
      </div>

      <div className='relative flex min-h-0 flex-1'>
        <div
          ref={listRef}
          data-testid='app-drawer-list'
          className='flex-1 overflow-y-auto px-3 py-3'
        >
          <div className='grid grid-cols-4 gap-2 sm:grid-cols-5 md:grid-cols-6'>
            {tiles.map(({ app, anchor }) => {
              const pinned = desktopIcons.includes(app.id)
              return (
                <ContextMenu key={app.id}>
                  <ContextMenuTrigger
                    render={
                      <button
                        type='button'
                        data-letter={anchor}
                        onClick={() => {
                          if (!props.selectionMode) {
                            props.onOpenApp(app)
                            return
                          }
                          if (pinned) removeIcon(app.id)
                          else addIcon(app.id)
                        }}
                        aria-pressed={props.selectionMode ? pinned : undefined}
                        className='hover:bg-accent flex flex-col items-center gap-2 rounded-xl p-2 transition-colors'
                        data-testid={`app-tile-${app.id}`}
                      >
                        <span className='bg-muted relative flex size-11 items-center justify-center rounded-2xl'>
                          <app.icon className='size-5' />
                          {props.selectionMode && (
                            <span
                              aria-hidden='true'
                              className={cn(
                                'border-border bg-background absolute -top-1 -right-1 flex size-4 items-center justify-center rounded-full border',
                                pinned
                                  ? 'text-primary'
                                  : 'text-muted-foreground'
                              )}
                            >
                              {pinned ? (
                                <Check className='size-3' />
                              ) : (
                                <Plus className='size-3' />
                              )}
                            </span>
                          )}
                        </span>
                        <span className='line-clamp-2 text-center text-xs leading-tight'>
                          {t(app.title)}
                        </span>
                      </button>
                    }
                  />
                  <ContextMenuContent>
                    <ContextMenuItem onClick={() => props.onOpenApp(app)}>
                      {t('Open')}
                    </ContextMenuItem>
                    <ContextMenuItem
                      onClick={() =>
                        pinned ? removeIcon(app.id) : addIcon(app.id)
                      }
                    >
                      {pinned ? t('Remove from desktop') : t('Add to desktop')}
                    </ContextMenuItem>
                  </ContextMenuContent>
                </ContextMenu>
              )
            })}
          </div>
          {tiles.length === 0 && (
            <p className='text-muted-foreground py-8 text-center text-sm'>
              {t('No results found')}
            </p>
          )}
        </div>

        <nav
          aria-label={t('Index')}
          data-testid='app-drawer-index'
          className='my-auto flex w-5 shrink-0 flex-col items-center gap-px overflow-y-auto py-2'
        >
          {INDEX_LETTERS.map((letter) => {
            const empty = !available.has(letter)
            return (
              <button
                key={letter}
                type='button'
                disabled={empty}
                onClick={() => scrollToLetter(letter)}
                className={cn(
                  'w-full text-[10px] leading-tight',
                  empty
                    ? 'text-muted-foreground/40'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {letter}
              </button>
            )
          })}
          {available.has('#') && (
            <button
              type='button'
              onClick={() => scrollToLetter('#')}
              className='text-muted-foreground hover:text-foreground w-full text-[10px] leading-tight'
            >
              #
            </button>
          )}
        </nav>
      </div>

      <div className='border-border/60 border-t px-3 pt-3 pb-4'>
        <div className='relative'>
          <Search className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2' />
          <Input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={t('Search apps')}
            data-testid='app-drawer-search'
            className='border-foreground/20 rounded-full pl-9'
          />
        </div>
      </div>
    </div>
  )
}
