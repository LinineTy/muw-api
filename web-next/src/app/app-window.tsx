// @muw-owned

import { Copy, Minus, Square, X } from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { cn } from '@/lib/utils'

import { AppHost } from './app-host'
import { AppWindowActiveProvider } from './app-window-active'
import { useAppInstancesStore, type AppInstance } from './instance-store'
import { useCloseGuard } from './use-close-guard'

/** 窗口拖动时的最小可见边距（避免整窗拖出视野找不回来） */
const EDGE_KEEP = 40
/** 缩放的最小尺寸：再小内容就没法看了 */
// 最小宽度得**小于**容器紧凑断点（480），否则窗口根本进不去紧凑态 ——
// 留出一段"手机宽度"区间（360~480）。
const MIN_W = 360
const MIN_H = 320

/**
 * 应用窗口。
 *
 * 内容直接渲染应用组件（不再用 iframe 承载）：最小化只改 `display`，React 树
 * 保留在原处，实例内部的页面状态、滚动位置都还在，恢复即所见。
 *
 * 交互照桌面系统：标题栏拖动 / 双击最大化、右上角 最小化·最大化·关闭、
 * 标题栏右键菜单（最小化 / 最大化 / 关闭 / 关闭其它 / 全部关闭）、
 * 右下角把手缩放。
 */
export function AppWindow(props: { instance: AppInstance }) {
  const { instance } = props
  const { t } = useTranslation()
  const sectionRef = useRef<HTMLElement>(null)
  const activate = useAppInstancesStore((s) => s.activate)
  const minimizeInstance = useAppInstancesStore((s) => s.minimize)
  const move = useAppInstancesStore((s) => s.move)
  const setGeometry = useAppInstancesStore((s) => s.setGeometry)
  const maximizeWindow = useAppInstancesStore((s) => s.maximizeWindow)
  const restoreWindowSize = useAppInstancesStore((s) => s.restoreWindowSize)
  const activeId = useAppInstancesStore((s) => s.activeId)
  const [dragging, setDragging] = useState(false)
  const { requestClose, requestCloseOthers, requestCloseAll, closeConfirm } =
    useCloseGuard()

  const isActive = activeId === instance.id

  /** 可用区 = 窗口所在容器（`main`），最大化就是铺满它 */
  const availableBounds = () => {
    const host = sectionRef.current?.parentElement
    if (!host) return { x: 0, y: 0, w: instance.w, h: instance.h }
    return { x: 0, y: 0, w: host.clientWidth, h: host.clientHeight }
  }

  const toggleMaximize = () => {
    if (instance.maximized) restoreWindowSize(instance.id)
    else maximizeWindow(instance.id, availableBounds())
  }

  const onTitleDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if ((event.target as HTMLElement).closest('button')) return
    activate(instance.id)
    if (instance.maximized) return

    // 指针事件挂在 window 上而不是靠 setPointerCapture：捕获失败（合成事件、
    // 指针移出元素）时事件会落到指针下方的元素上，拖动会静默失效。
    const startX = event.clientX
    const startY = event.clientY
    const originX = instance.x
    const originY = instance.y
    const clampX = (value: number) =>
      Math.min(
        Math.max(value, -(instance.w - EDGE_KEEP)),
        window.innerWidth - EDGE_KEEP
      )
    const clampY = (value: number) =>
      Math.min(Math.max(value, 0), window.innerHeight - EDGE_KEEP)

    // 手势期间只写 DOM、不进 store：每帧提交坐标会让窗口树（含窗口里的页面）整体
    // 重渲染，拖动因此发卡；松手时才提交一次（提交后 React 写回同一组数值）。
    const el = sectionRef.current
    let frame = 0
    let pending: { x: number; y: number } | null = null
    const apply = () => {
      frame = 0
      if (!el || !pending) return
      el.style.left = `${pending.x}px`
      el.style.top = `${pending.y}px`
    }
    const onMove = (moveEvent: PointerEvent) => {
      pending = {
        x: clampX(originX + moveEvent.clientX - startX),
        y: clampY(originY + moveEvent.clientY - startY),
      }
      if (!frame) frame = requestAnimationFrame(apply)
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onUp)
      if (frame) {
        cancelAnimationFrame(frame)
        frame = 0
      }
      el?.removeAttribute('data-gesture')
      if (pending) move(instance.id, pending.x, pending.y)
      setDragging(false)
    }

    el?.setAttribute('data-gesture', 'move')
    setDragging(true)
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onUp)
  }

  /** 右下角把手：缩放（最小尺寸与容器范围都收在 clamp 里） */
  const onResizeDown = (event: React.PointerEvent<HTMLDivElement>) => {
    event.stopPropagation()
    activate(instance.id)
    const startX = event.clientX
    const startY = event.clientY
    const originW = instance.w
    const originH = instance.h
    const host = sectionRef.current?.parentElement
    const maxW = host?.clientWidth ?? window.innerWidth
    const maxH = host?.clientHeight ?? window.innerHeight

    // 同拖动：手势期间直接改 DOM 宽高（容器查询会随之重算），松手时才进 store。
    const el = sectionRef.current
    let frame = 0
    let pending: { w: number; h: number } | null = null
    const apply = () => {
      frame = 0
      if (!el || !pending) return
      el.style.width = `${pending.w}px`
      el.style.height = `${pending.h}px`
    }
    const onMove = (moveEvent: PointerEvent) => {
      pending = {
        w: Math.min(
          Math.max(originW + moveEvent.clientX - startX, MIN_W),
          maxW
        ),
        h: Math.min(
          Math.max(originH + moveEvent.clientY - startY, MIN_H),
          maxH
        ),
      }
      if (!frame) frame = requestAnimationFrame(apply)
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onUp)
      if (frame) {
        cancelAnimationFrame(frame)
        frame = 0
      }
      el?.removeAttribute('data-gesture')
      if (pending) setGeometry(instance.id, pending)
    }

    el?.setAttribute('data-gesture', 'resize')
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onUp)
  }

  return (
    <section
      ref={sectionRef}
      aria-label={t(instance.title)}
      data-testid={`app-window-${instance.appId}`}
      data-shell-surface='window'
      hidden={instance.minimized}
      onPointerDown={() => {
        if (!isActive) activate(instance.id)
      }}
      style={{
        left: instance.x,
        top: instance.y,
        width: instance.w,
        height: instance.h,
        zIndex: instance.zIndex,
      }}
      className={cn(
        'bg-[var(--surface-panel)] absolute flex flex-col overflow-hidden border border-border/60',
        // 开/关窗动画走 CSS 关键帧：动画结束即回到无 transform 状态，
        // 不会像常驻 transform 那样给窗口内 fixed 浮层再造一层包含块。
        instance.closing ? 'shell-window-out' : 'shell-window-in',
        instance.maximized ? 'rounded-none' : 'rounded-2xl',
        isActive
          ? 'border-primary/40 ring-primary/25 shadow-[0_24px_80px_rgba(0,0,0,0.22)] ring-1'
          : 'opacity-95 shadow-[0_12px_40px_rgba(0,0,0,0.12)]',
        dragging && 'select-none',
        // 手势期间给合成器提示；模糊归主题层管（见 theme-presets.css 壳层配方）
        'data-[gesture]:will-change-[width,height,left,top]'
      )}
    >
      <ContextMenu>
        <ContextMenuTrigger
          render={
            <div
              onPointerDown={onTitleDown}
              onDoubleClick={toggleMaximize}
              className={cn(
                'flex h-9 shrink-0 touch-none items-center gap-2 border-b border-border/60 px-3',
                dragging ? 'cursor-grabbing' : 'cursor-grab'
              )}
            >
              <span className='truncate text-xs font-medium'>
                {t(instance.title)}
              </span>
              <div className='ml-auto flex items-center'>
                <button
                  type='button'
                  aria-label={t('Minimize window')}
                  title={t('Minimize window')}
                  onClick={() => minimizeInstance(instance.id)}
                  className='text-muted-foreground hover:bg-accent hover:text-foreground flex size-6 items-center justify-center rounded-md'
                >
                  <Minus className='size-3' aria-hidden='true' />
                </button>
                <button
                  type='button'
                  aria-label={
                    instance.maximized
                      ? t('Restore window')
                      : t('Maximize window')
                  }
                  title={
                    instance.maximized
                      ? t('Restore window')
                      : t('Maximize window')
                  }
                  onClick={toggleMaximize}
                  className='text-muted-foreground hover:bg-accent hover:text-foreground flex size-6 items-center justify-center rounded-md'
                >
                  {instance.maximized ? (
                    <Copy className='size-3' aria-hidden='true' />
                  ) : (
                    <Square className='size-3' aria-hidden='true' />
                  )}
                </button>
                <button
                  type='button'
                  aria-label={t('Close window')}
                  title={t('Close window')}
                  onClick={() => requestClose(instance.id)}
                  className='text-muted-foreground hover:bg-accent hover:text-foreground flex size-6 items-center justify-center rounded-md'
                >
                  <X className='size-3' aria-hidden='true' />
                </button>
              </div>
            </div>
          }
        />
        <ContextMenuContent>
          <ContextMenuItem onClick={() => minimizeInstance(instance.id)}>
            {t('Minimize window')}
          </ContextMenuItem>
          <ContextMenuItem onClick={toggleMaximize}>
            {instance.maximized ? t('Restore window') : t('Maximize window')}
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem onClick={() => requestClose(instance.id)}>
            {t('Close window')}
          </ContextMenuItem>
          <ContextMenuItem onClick={() => requestCloseOthers(instance.id)}>
            {t('Close other windows')}
          </ContextMenuItem>
          <ContextMenuItem onClick={requestCloseAll}>
            {t('Close all windows')}
          </ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>

      {/* 内容画布：单开页面时这层由布局的 [data-slot='sidebar-inset'] 提供，
          壳里没有那层 —— 不铺的话窗口只剩 15% 的玻璃底，看着像"窗口没有背景"。 */}
      <div
        data-shell-surface='canvas'
        className='bg-[var(--surface-canvas)] relative min-h-0 flex-1 overflow-hidden'
      >
        {/* 刷新恢复出来的实例先不挂载内容，唤起（激活）时才挂 */}
        {instance.mounted ? (
          <AppWindowActiveProvider active={isActive}>
            <AppHost instance={instance} />
          </AppWindowActiveProvider>
        ) : null}
      </div>

      {!instance.maximized && (
        <div
          role='presentation'
          data-testid={`app-window-resize-${instance.appId}`}
          onPointerDown={onResizeDown}
          className='absolute right-0 bottom-0 size-4 cursor-nwse-resize'
        >
          {/* 书名号弧线：与窗口圆角平行的一道细弧，提示"这儿能拉" */}
          <svg
            viewBox='0 0 16 16'
            className='text-muted-foreground/50 size-full'
            aria-hidden='true'
          >
            <path
              d='M15 5.5A9.5 9.5 0 0 1 5.5 15'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.5'
              strokeLinecap='round'
            />
          </svg>
        </div>
      )}
      {closeConfirm}
    </section>
  )
}
