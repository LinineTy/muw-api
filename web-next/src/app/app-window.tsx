// @muw-owned

import { Minus, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { AppHost } from './app-host'
import { useAppInstancesStore, type AppInstance } from './instance-store'

/** 窗口拖动时的最小可见边距（避免整窗拖出视野找不回来） */
const EDGE_KEEP = 40

/**
 * 应用窗口。
 *
 * 内容直接渲染应用组件（不再用 iframe 承载）：最小化只改 `display`，React 树
 * 保留在原处，实例内部的页面状态、滚动位置都还在，恢复即所见。
 */
export function AppWindow(props: { instance: AppInstance }) {
  const { instance } = props
  const { t } = useTranslation()
  const activate = useAppInstancesStore((s) => s.activate)
  const closeInstance = useAppInstancesStore((s) => s.close)
  const minimizeInstance = useAppInstancesStore((s) => s.minimize)
  const move = useAppInstancesStore((s) => s.move)
  const activeId = useAppInstancesStore((s) => s.activeId)
  const [dragging, setDragging] = useState(false)

  const isActive = activeId === instance.id

  const onTitleDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if ((event.target as HTMLElement).closest('button')) return
    activate(instance.id)

    // 指针事件挂在 window 上而不是靠 setPointerCapture：捕获失败（合成事件、
    // 指针移出元素）时事件会落到指针下方的元素上，拖动会静默失效。
    const startX = event.clientX
    const startY = event.clientY
    const originX = instance.x
    const originY = instance.y
    const clampX = (value: number) =>
      Math.min(Math.max(value, -(instance.w - EDGE_KEEP)), window.innerWidth - EDGE_KEEP)
    const clampY = (value: number) =>
      Math.min(Math.max(value, 0), window.innerHeight - EDGE_KEEP)

    const onMove = (moveEvent: PointerEvent) => {
      move(
        instance.id,
        clampX(originX + moveEvent.clientX - startX),
        clampY(originY + moveEvent.clientY - startY)
      )
    }
    const onUp = () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onUp)
      setDragging(false)
    }

    setDragging(true)
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onUp)
  }

  return (
    <section
      aria-label={t(instance.title)}
      data-testid={`app-window-${instance.appId}`}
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
        'absolute flex flex-col overflow-hidden rounded-2xl border border-border/60 bg-card/70 backdrop-blur-[8px] saturate-150',
        isActive
          ? 'border-primary/40 ring-primary/25 shadow-[0_24px_80px_rgba(0,0,0,0.22)] ring-1'
          : 'opacity-95 shadow-[0_12px_40px_rgba(0,0,0,0.12)]',
        dragging && 'select-none'
      )}
    >
      <div
        onPointerDown={onTitleDown}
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
            className='flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground'
          >
            <Minus className='size-3' aria-hidden='true' />
          </button>
          <button
            type='button'
            aria-label={t('Close window')}
            title={t('Close window')}
            onClick={() => closeInstance(instance.id)}
            className='flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground'
          >
            <X className='size-3' aria-hidden='true' />
          </button>
        </div>
      </div>

      <div className='relative min-h-0 flex-1 overflow-hidden'>
        {/* 刷新恢复出来的实例先不挂载内容，唤起（激活）时才挂 */}
        {instance.mounted ? <AppHost instance={instance} /> : null}
      </div>
    </section>
  )
}
