import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

/**
 * 独立整页（错误页、初始化向导）的入场包裹：不在 PublicLayout 与认证壳里，
 * 单独套一层，用的还是 styles/index.css 里那条 [data-page-enter] 规则。
 */
export function PageEnter(props: { children: ReactNode; className?: string }) {
  return (
    <div data-page-enter className={cn('min-h-svh', props.className)}>
      {props.children}
    </div>
  )
}
