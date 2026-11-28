// @muw-owned

import { useEffect, useRef, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'

import { WIDGETS } from '@/components/layout/components/shell/widget-registry'

/** 多格组件内部格子之间的缝：取 4px，与组件之间的间距一致（原来无缝会贴死，
 *  给到 12px 又比外侧间距还宽、不协调）。 */
const WIDGET_INNER_GAP = '0.25rem'
import { useWidgetStore } from '@/components/layout/components/shell/widget-store'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { cn } from '@/lib/utils'

import { useDesktopIconsStore } from './desktop-icons'
import {
  WIDGET_SPAN,
  cellBox,
  clampCell,
  measureGrid,
  resolveLayout,
  useDesktopLayoutStore,
  type DesktopMetrics,
  type DesktopSpan,
} from './desktop-layout'
import { getApp } from './manifest'
import { useOpenApp } from './open-app'
import type { AppEntry } from './types'

/**
 * 桌面：**整张桌面一块网格** —— 图标（1×1）与小组件（2×1 / 3×2…）混排在同一张
 * 格子上，位置由落格坐标决定（见 desktop-layout.ts），所以能自由混搭、也能拖动。
 *
 * - 图标从抽屉右键「添加到桌面」来；图标/组件各自右键有自己的菜单
 * - 桌面空白处右键 →「整理桌面」：进去之后**所有条目都可拖**，松手吸附格子，
 *   压到别人就把对方**挤到最近空位**（挤开的结果一并落盘）
 * - 网格度量（列 7rem / 行 6.25rem / 缝 0.25·0.5rem），所以图标与组件卡对齐
 * - 窗口是绝对定位的兄弟层，天然盖在桌面之上，最小化后桌面自然露出
 */
const ICON_SPAN: DesktopSpan = { col: 1, row: 1 }

type DesktopItem =
  | {
      key: string
      span: DesktopSpan
      region: 'left'
      kind: 'app'
      app: AppEntry
    }
  | {
      key: string
      span: DesktopSpan
      region: 'right'
      kind: 'widget'
      id: string
      Render: (typeof WIDGETS)[number]['Render']
    }

export function AppDesktop() {
  const { t } = useTranslation()
  // 首帧先不出入场：等桌面真正画出来一帧后再挂动画类，避免刷新/登录跳转时
  // 动画在首帧之前就跑完，看起来"有时候有、有时候没有"
  const [entered, setEntered] = useState(false)
  const ids = useDesktopIconsStore((state) => state.ids)
  const removeIcon = useDesktopIconsStore((state) => state.remove)
  const hiddenWidgets = useWidgetStore((state) => state.hidden)
  const cells = useDesktopLayoutStore((state) => state.cells)
  const setCells = useDesktopLayoutStore((state) => state.setCells)
  const [editing, setEditing] = useState(false)
  const [drag, setDrag] = useState<{
    key: string
    dx: number
    dy: number
  } | null>(null)
  const [size, setSize] = useState({ w: 0, h: 0 })
  const [rootFont, setRootFont] = useState(16)
  const boardRef = useRef<HTMLDivElement>(null)
  const openApp = useOpenApp()

  useEffect(() => {
    const node = boardRef.current
    if (!node) return
    const update = () => {
      setSize({ w: node.clientWidth, h: node.clientHeight })
      setRootFont(
        Number.parseFloat(
          getComputedStyle(document.documentElement).fontSize
        ) || 16
      )
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(node)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    let inner = 0
    const outer = requestAnimationFrame(() => {
      inner = requestAnimationFrame(() => setEntered(true))
    })
    return () => {
      cancelAnimationFrame(outer)
      cancelAnimationFrame(inner)
    }
  }, [])

  const metrics: DesktopMetrics = measureGrid(size.w, size.h, rootFont)
  const apps = ids.map((id) => getApp(id)).filter((app) => app !== undefined)
  const widgets = WIDGETS.filter((entry) => !hiddenWidgets[entry.id])
  const items: DesktopItem[] = [
    ...apps.map((app) => ({
      key: `app:${app.id}`,
      span: ICON_SPAN,
      region: 'left' as const,
      kind: 'app' as const,
      app,
    })),
    ...widgets.map((entry) => ({
      key: `widget:${entry.id}`,
      span: WIDGET_SPAN[entry.size],
      region: 'right' as const,
      kind: 'widget' as const,
      id: entry.id,
      Render: entry.Render,
    })),
  ]
  const layout = resolveLayout(
    items.map(({ key, span, region }) => ({ key, span, region })),
    cells,
    metrics
  )

  const startDrag =
    (item: DesktopItem) => (event: React.PointerEvent<HTMLDivElement>) => {
      if (!editing) return
      event.preventDefault()
      event.stopPropagation()
      const startX = event.clientX
      const startY = event.clientY
      setDrag({ key: item.key, dx: 0, dy: 0 })

      const onMove = (moveEvent: PointerEvent) => {
        setDrag({
          key: item.key,
          dx: moveEvent.clientX - startX,
          dy: moveEvent.clientY - startY,
        })
      }
      const onUp = () => {
        window.removeEventListener('pointermove', onMove)
        window.removeEventListener('pointerup', onUp)
        window.removeEventListener('pointercancel', onUp)
        const board = boardRef.current
        const node = board?.querySelector<HTMLElement>(
          `[data-desktop-item="${item.key}"]`
        )
        if (board && node) {
          const boardRect = board.getBoundingClientRect()
          const rect = node.getBoundingClientRect()
          const stepX = metrics.colW + metrics.gapX
          const stepY = metrics.rowH + metrics.gapY
          const target = clampCell(
            {
              col: Math.round((rect.left - boardRect.left) / stepX),
              row: Math.round((rect.top - boardRect.top) / stepY),
            },
            item.span,
            metrics
          )
          // 落格 + 挤开一次算完，并把结果整份落盘 —— 被挤开的条目也不会下次弹回去
          setCells(
            resolveLayout(
              items.map(({ key, span, region }) => ({ key, span, region })),
              { ...cells, [item.key]: target },
              metrics
            )
          )
        }
        setDrag(null)
      }

      window.addEventListener('pointermove', onMove)
      window.addEventListener('pointerup', onUp)
      window.addEventListener('pointercancel', onUp)
    }

  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <div className='h-full w-full p-4'>
            <div
              ref={boardRef}
              data-shell-desktop=''
              data-testid='app-desktop-board'
              className={cn(
                'relative h-full w-full',
                editing &&
                  'surface-tint-15 rounded-xl outline-1 outline-dashed outline-border'
              )}
            >
              {items.map((item, index) => {
                const cell = layout[item.key] ?? { col: 0, row: 0 }
                const box = cellBox(cell, item.span, metrics)
                const dragging = drag?.key === item.key
                return (
                  <div
                    key={item.key}
                    data-desktop-item={item.key}
                    data-testid={`desktop-item-${item.key.replace(':', '-')}`}
                    onPointerDown={startDrag(item)}
                    style={{
                      left: box.left,
                      top: box.top,
                      width: box.width,
                      height: box.height,
                      transform: dragging
                        ? `translate(${drag.dx}px, ${drag.dy}px)`
                        : undefined,
                      zIndex: dragging ? 30 : undefined,
                    }}
                    className={cn(
                      'absolute flex items-center justify-center',
                      editing &&
                        'cursor-move touch-none rounded-xl ring-1 ring-primary/40 ring-dashed'
                    )}
                  >
                    <div
                      className={cn(
                        'h-full w-full',
                        entered && 'desktop-item-enter',
                        item.kind === 'widget' && 'grid',
                        editing && 'pointer-events-none'
                      )}
                      style={
                        {
                          ...(item.kind === 'widget'
                            ? {
                                gridTemplateColumns: `repeat(${item.span.col}, 1fr)`,
                                gridTemplateRows: `repeat(${item.span.row}, 1fr)`,
                                // 多格组件内部的格子之间要有缝：2x1 的 system-load 是
                                // 两个 1x1（CPU/内存），没 gap 时两张卡严丝合缝贴一起。
                                gap: WIDGET_INNER_GAP,
                              }
                            : {}),
                          '--desktop-item-delay': `${120 + Math.min(index, 10) * 70}ms`,
                        } as CSSProperties
                      }
                    >
                      {item.kind === 'widget' ? (
                        <item.Render />
                      ) : (
                        <DesktopIcon
                          app={item.app}
                          onOpen={() => openApp(item.app)}
                          onRemove={() => removeIcon(item.app.id)}
                        />
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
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

/** 桌面图标：点击打开、右键可移除 */
function DesktopIcon(props: {
  app: AppEntry
  onOpen: () => void
  onRemove: () => void
}) {
  const { t } = useTranslation()

  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <button
            type='button'
            data-testid={`desktop-icon-${props.app.id}`}
            onClick={props.onOpen}
            title={t(props.app.title)}
            className='group hover:bg-popover/40 focus-visible:ring-ring/40 flex h-full w-full flex-col items-center justify-center gap-2 rounded-xl px-1 py-2 transition-colors outline-none focus-visible:ring-2'
          >
            <span
              style={{
                borderRadius: 'max(0px, calc(var(--radius) * 1.4 - 0.25rem))',
              }}
              data-shell-surface='tile'
              className='border-border/40 group-hover:border-border/70 flex size-14 items-center justify-center border bg-[var(--surface-panel)] transition-transform duration-200 group-hover:scale-[1.04]'
            >
              <props.app.icon className='size-6' aria-hidden='true' />
            </span>
            <span className='line-clamp-2 w-full text-center text-xs leading-tight'>
              {t(props.app.title)}
            </span>
          </button>
        }
      />
      <ContextMenuContent>
        <ContextMenuItem onClick={props.onOpen}>{t('Open')}</ContextMenuItem>
        <ContextMenuItem onClick={props.onRemove}>
          {t('Remove from desktop')}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  )
}
