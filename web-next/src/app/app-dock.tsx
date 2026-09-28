// @muw-owned

import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { MOTION_TRANSITION, MOTION_VARIANTS } from '@/lib/motion'
import { cn } from '@/lib/utils'

import { useAppInstancesStore } from './instance-store'
import { getApp } from './manifest'

/**
 * 底部 Dock：已打开窗口的**图标球**（与旧壳 os-dock 同一套手感）。
 *
 * - 纯图标、无文字：应用名走悬浮气泡与 `title`
 * - 点击按 macOS 习惯：已最小化 → 唤起；当前激活 → 最小化；其余 → 置顶
 * - 右下小点标运行状态（激活 / 最小化 / 运行中）；右键给关闭菜单
 * - 没有已打开窗口时整个 Dock 不渲染（此时 Dock 无内容可放）
 */

const BALL =
  'text-muted-foreground hover:text-foreground relative flex size-10 items-center' +
  ' justify-center rounded-xl pb-0.5 transition-all duration-200' +
  ' ease-[cubic-bezier(0.16,1,0.3,1)] hover:-translate-y-1.5 hover:bg-accent'

const DOT = {
  active: 'bg-foreground size-1.5',
  minimized: 'bg-muted-foreground/40 size-1',
  running: 'bg-muted-foreground/70 size-1',
} as const

export function AppDock() {
  const { t } = useTranslation()
  const instances = useAppInstancesStore((state) => state.instances)
  const activeId = useAppInstancesStore((state) => state.activeId)
  const activate = useAppInstancesStore((state) => state.activate)
  const minimize = useAppInstancesStore((state) => state.minimize)
  const restore = useAppInstancesStore((state) => state.restore)
  const close = useAppInstancesStore((state) => state.close)
  const closeAll = useAppInstancesStore((state) => state.closeAll)
  const [hovered, setHovered] = useState<string | null>(null)

  if (instances.length === 0) return null

  const closeOthers = (id: string) => {
    for (const instance of instances) {
      if (instance.id !== id) close(instance.id)
    }
  }

  const onBallClick = (id: string, minimized: boolean) => {
    if (minimized) {
      restore(id)
      return
    }
    if (id === activeId) {
      minimize(id)
      return
    }
    activate(id)
  }

  return (
    <nav
      aria-label='Dock Windows'
      data-testid='dock'
      className='bg-popover/70 border-border/60 fixed bottom-3 left-1/2 z-[60] flex -translate-x-1/2 items-end gap-1 rounded-2xl border px-2 py-1.5 shadow-[0_12px_40px_rgba(0,0,0,0.16)] saturate-150 backdrop-blur-[8px]'
    >
      {instances.map((instance) => {
        const Icon = getApp(instance.appId)?.icon
        const label = t(instance.title)
        const activeHere = instance.id === activeId && !instance.minimized
        let dotKey: keyof typeof DOT = 'running'
        if (instance.minimized) dotKey = 'minimized'
        else if (activeHere) dotKey = 'active'

        return (
          <ContextMenu key={instance.id}>
            <ContextMenuTrigger
              render={
                <button
                  type='button'
                  aria-label={label}
                  title={label}
                  data-testid={`dock-${instance.appId}`}
                  onClick={() => onBallClick(instance.id, instance.minimized)}
                  onMouseEnter={() => setHovered(instance.id)}
                  onMouseLeave={() => setHovered(null)}
                  className={cn(BALL, activeHere && 'text-foreground')}
                >
                  {Icon ? (
                    <Icon className='size-[1.15rem]' aria-hidden='true' />
                  ) : null}
                  <span
                    className={cn(
                      'absolute bottom-0.5 rounded-full transition-all',
                      DOT[dotKey]
                    )}
                  />
                  <AnimatePresence>
                    {hovered === instance.id ? (
                      <motion.span
                        initial='hidden'
                        animate='visible'
                        exit='hidden'
                        variants={MOTION_VARIANTS}
                        transition={MOTION_TRANSITION}
                        className='bg-popover border-border/60 text-foreground pointer-events-none absolute -top-9 rounded-md border px-2 py-1 text-xs whitespace-nowrap shadow-md backdrop-blur'
                      >
                        {label}
                      </motion.span>
                    ) : null}
                  </AnimatePresence>
                </button>
              }
            />
            <ContextMenuContent>
              <ContextMenuItem onClick={() => close(instance.id)}>
                {t('Close window')}
              </ContextMenuItem>
              <ContextMenuItem onClick={() => closeOthers(instance.id)}>
                {t('Close other windows')}
              </ContextMenuItem>
              <ContextMenuItem onClick={closeAll}>
                {t('Close all windows')}
              </ContextMenuItem>
            </ContextMenuContent>
          </ContextMenu>
        )
      })}
    </nav>
  )
}
