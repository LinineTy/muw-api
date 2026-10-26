// @muw-owned
import { useEffect, useState } from 'react'

import {
  APP_LOADING_TIMING,
  appLoadingBrandName,
  msUntilRoundGone,
  readSplashRound,
  splashContinuationVisible,
} from '@/lib/app-loading'

/**
 * 「一轮播完再放行」的闸门(React 侧)。
 *
 * 首屏那份内联占位由 `routes/__root.tsx` 按内联量到的真实起止撤下；这里是给
 * 应用内部自己渲染占位的场景(如首页内容未就绪)用同一条规则。
 *
 * ⚠️ 两条时钟必须一起看：**内容就绪**与**这一轮播完**是两件事。
 * 早先这里把 `active` 直接当"可以不要占位了"，内容一就绪就放行 ⇒ 刷得快时
 * 首屏那一轮才浮了一半就被抽走（线上就是「播了一半就进去了」）。
 * 现在拆成两半：`roundDone` 只由首屏那一轮的相位决定，与内容何时就绪无关。
 *
 * 返回 true = 内容可以露面。
 */
export function useAppLoadingGate(contentReady: boolean): boolean {
  // 首屏那一轮还在屏上才守它(那是"播完再放行"的本意);应用内切回首页是新的挂载,
  // 没有首屏轮次要保护 —— 若照样等一轮,每点一次首页都要白等 ~2.2s。
  const [roundDone, setRoundDone] = useState(() => !splashContinuationVisible())

  useEffect(() => {
    if (roundDone) return
    const bootRound = readSplashRound()
    const letterCount = Array.from(appLoadingBrandName()).length
    let reduced = false
    try {
      reduced =
        window.matchMedia('(prefers-reduced-motion: reduce)').matches ||
        Boolean(bootRound?.reduced)
    } catch {
      reduced = Boolean(bootRound?.reduced)
    }
    // 逐字动画是轮播的:等到「当前这一轮全部消失」再放行(空白停顿里则立刻放行,
    // 屏上没东西在演,不存在截断动画的问题)。
    const holdFor = reduced
      ? APP_LOADING_TIMING.reducedMotionHoldMs
      : msUntilRoundGone(bootRound, letterCount)

    let timer: number | undefined
    // 首帧再起算:与逐字上浮动画的时钟对齐(动画也是从首次渲染起算)
    const raf = window.requestAnimationFrame(() => {
      if (holdFor <= 0) {
        setRoundDone(true)
        return
      }
      timer = window.setTimeout(() => setRoundDone(true), holdFor)
    })
    return () => {
      window.cancelAnimationFrame(raf)
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [roundDone])

  return contentReady && roundDone
}
