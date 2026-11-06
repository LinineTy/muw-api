// @muw-owned

import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus } from 'lucide-react'

import { cn } from '@/lib/utils'

import { useDesktopIconsStore } from './desktop-icons'
import { getApp } from './manifest'
import type { AppEntry } from './types'

/** 长按多久进整理模式：太短与滚动冲突，太长让人觉得没反应。 */
const ARRANGE_HOLD_MS = 500
/** 手指挪动超过这个距离就当作滚动，取消长按计时。 */
const MOVE_TOLERANCE_PX = 10

/**
 * 手机主页：桌面图标的一屏网格（4 列）。
 *
 * 与 PC 桌面共用同一份图标集合（`useDesktopIconsStore`），所以"抽屉里添加到桌面"
 * 在两端是同一件事；顺序也存在那份偏好里（拖动换位直接改数组顺序）。
 * 小组件不在手机上提供 —— 只有图标。
 *
 * 交互：
 * - 单击图标打开应用
 * - 长按图标进整理模式：图标可拖、左上角出现移除按钮，末尾多一个「+」去抽屉添加
 * - 整理模式下点空白处退出
 */
export function MobileHome(props: {
  arranging: boolean
  onArrangeChange: (value: boolean) => void
  onOpenApp: (app: AppEntry) => void
  onOpenDrawer: () => void
}) {
  const { t } = useTranslation()
  const ids = useDesktopIconsStore((state) => state.ids)
  const remove = useDesktopIconsStore((state) => state.remove)
  const move = useDesktopIconsStore((state) => state.move)
  const [drag, setDrag] = useState<{ id: string; dx: number; dy: number } | null>(
    null
  )
  const holdTimer = useRef<number | null>(null)

  const apps = ids
    .map((id) => getApp(id))
    .filter((app): app is AppEntry => app !== undefined)

  const clearHold = () => {
    if (holdTimer.current !== null) {
      window.clearTimeout(holdTimer.current)
      holdTimer.current = null
    }
  }

  const startHold = (app: AppEntry) => (event: React.PointerEvent) => {
    if (props.arranging) return
    const startX = event.clientX
    const startY = event.clientY
    const cancel = (moveEvent: PointerEvent) => {
      if (
        Math.abs(moveEvent.clientX - startX) > MOVE_TOLERANCE_PX ||
        Math.abs(moveEvent.clientY - startY) > MOVE_TOLERANCE_PX
      ) {
        clearHold()
      }
    }
    window.addEventListener('pointermove', cancel)
    window.addEventListener('pointerup', cancel, { once: true })
    clearHold()
    holdTimer.current = window.setTimeout(() => {
      window.removeEventListener('pointermove', cancel)
      props.onArrangeChange(true)
    }, ARRANGE_HOLD_MS)
    void app
  }

  /** 整理模式下的拖动换位：松手时落在哪个图标上，就插到那个位置。 */
  const startDrag = (app: AppEntry) => (event: React.PointerEvent) => {
    if (!props.arranging) return
    event.preventDefault()
    event.stopPropagation()
    const startX = event.clientX
    const startY = event.clientY
    setDrag({ id: app.id, dx: 0, dy: 0 })

    const onMove = (moveEvent: PointerEvent) => {
      setDrag({
        id: app.id,
        dx: moveEvent.clientX - startX,
        dy: moveEvent.clientY - startY,
      })
    }
    const onUp = (upEvent: PointerEvent) => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onUp)
      // 落位按"离松手点最近的另一个图标"算：被拖的那块正跟着指针走，
      // 用 elementFromPoint 只会命中它自己。
      let nearestId: string | null = null
      let nearestDistance = Number.POSITIVE_INFINITY
      for (const node of Array.from(
        document.querySelectorAll<HTMLElement>('[data-home-icon]')
      )) {
        const id = node.dataset.homeIcon
        if (!id || id === app.id) continue
        const rect = node.getBoundingClientRect()
        const cx = rect.left + rect.width / 2
        const cy = rect.top + rect.height / 2
        const distance = Math.hypot(upEvent.clientX - cx, upEvent.clientY - cy)
        if (distance < nearestDistance) {
          nearestDistance = distance
          nearestId = id
        }
      }
      // 超过一格半就算"没拖到别人身上"，保持原位。
      const cellLimit = 110
      if (nearestId && nearestDistance <= cellLimit) {
        const toIndex = ids.indexOf(nearestId)
        if (toIndex >= 0) move(app.id, toIndex)
      }
      setDrag(null)
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onUp)
  }

  return (
    <div
      data-testid='mobile-home'
      data-shell-desktop=''
      className='h-full overflow-y-auto px-4 py-5'
      onClick={() => {
        if (props.arranging) props.onArrangeChange(false)
      }}
    >
      {apps.length === 0 ? (
        <p className='text-muted-foreground py-10 text-center text-sm'>
          {t('Open an app to get started')}
        </p>
      ) : (
        <div className='grid grid-cols-4 gap-x-2 gap-y-4'>
          {apps.map((app) => {
            const dragging = drag?.id === app.id
            return (
              <div
                key={app.id}
                data-home-icon={app.id}
                data-testid={`home-icon-${app.id}`}
                className={cn(
                  'relative flex flex-col items-center',
                  props.arranging && 'touch-none'
                )}
                onPointerDown={startHold(app)}
                style={
                  dragging
                    ? {
                        transform: `translate(${drag.dx}px, ${drag.dy}px)`,
                        zIndex: 30,
                      }
                    : undefined
                }
              >
                {props.arranging && (
                  <button
                    type='button'
                    aria-label={t('Remove from desktop')}
                    data-testid={`home-remove-${app.id}`}
                    onClick={(event) => {
                      event.stopPropagation()
                      remove(app.id)
                    }}
                    className='border-border bg-background text-muted-foreground absolute -top-1 -left-1 z-10 flex size-5 items-center justify-center rounded-full border text-xs leading-none shadow-sm'
                  >
                    ×
                  </button>
                )}
                <button
                  type='button'
                  aria-label={t(app.title)}
                  onClick={(event) => {
                    event.stopPropagation()
                    if (props.arranging) return
                    props.onOpenApp(app)
                  }}
                  onPointerDown={props.arranging ? startDrag(app) : undefined}
                  className={cn(
                    'flex w-full flex-col items-center gap-1.5 outline-none',
                    props.arranging && 'cursor-move'
                  )}
                >
                  <span
                    data-shell-surface='tile'
                    className={cn(
                      'border-border/40 flex size-14 items-center justify-center rounded-[calc(var(--radius)*1.4)] border bg-[var(--surface-panel)]',
                      props.arranging && 'ring-primary/40 ring-1 ring-dashed'
                    )}
                  >
                    <app.icon className='size-6' aria-hidden='true' />
                  </span>
                  <span className='line-clamp-2 w-full text-center text-[11px] leading-tight'>
                    {t(app.title)}
                  </span>
                </button>
              </div>
            )
          })}
          {props.arranging && (
            <button
              type='button'
              aria-label={t('Add to desktop')}
              data-testid='home-add'
              onClick={(event) => {
                event.stopPropagation()
                props.onOpenDrawer()
              }}
              className='flex flex-col items-center gap-1.5'
            >
              <span className='border-border/60 text-muted-foreground flex size-14 items-center justify-center rounded-[calc(var(--radius)*1.4)] border border-dashed'>
                <Plus className='size-5' aria-hidden='true' />
              </span>
              <span className='text-muted-foreground text-[11px] leading-tight'>
                {t('Add to desktop')}
              </span>
            </button>
          )}
        </div>
      )}
      {props.arranging && (
        <p className='text-muted-foreground mt-4 text-center text-xs'>
          {t('Drag icons to reorder; tap × to remove')}
        </p>
      )}
    </div>
  )
}
