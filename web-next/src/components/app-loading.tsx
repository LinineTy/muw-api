// @muw-owned
import { useState } from 'react'

import {
  appLoadingBrandName,
  splashLetterDelayMs,
  splashRoundPhaseMs,
} from '@/lib/app-loading'

import { cn } from '@/lib/utils'

type AppLoadingProps = {
  className?: string
  name?: string
}

/**
 * 加载占位:站点名逐字轮播(浮起 → 停留 → 淡出),用于首屏/内容未就绪的空窗。
 * 视觉与 `index.html` 内联的那份一致(见 `@/lib/app-loading` 顶部说明)。
 */
export function AppLoading(props: AppLoadingProps) {
  const name = props.name?.trim() || appLoadingBrandName()
  // ⚠️ 相位只在挂载时取一次：每次渲染现取会让 animation-delay 变化，动画随即跳到
  // 另一个相位 —— 内容就绪那一次重渲染正好和占位开始淡出挤在同一帧，于是「整块名字
  // 突然出现在半透明浮层里、随后 300ms 一动不动」。挂载时取一次，之后就是同一轮。
  const [phase] = useState(() => splashRoundPhaseMs())

  return (
    <span
      className={cn('app-loading-brand', props.className)}
      aria-hidden='true'
    >
      {Array.from(name).map((char, index) => (
        <span
          // 站点名是定长字符串(不会重排),逐字位置就是它的身份
          // oxlint-disable-next-line react/no-array-index-key
          key={`${char}-${index}`}
          className={cn('app-loading-letter')}
          // 与 index.html 的内联占位同一轮:接着它的相位算延迟(负数 = 从中途接上),
          // 不在首屏半途时从 150ms + 40ms/字 起算。
          // ⚠️ 轮播没有终态:不许再做"播完就静态显示"——那会让这份占位在一轮之后冻住
          // (首屏那份还在转,这里却不动了,看着就是卡死)。
          style={{ animationDelay: `${splashLetterDelayMs(index, phase)}ms` }}
        >
          {char === ' ' ? '\u00a0' : char}
        </span>
      ))}
    </span>
  )
}
