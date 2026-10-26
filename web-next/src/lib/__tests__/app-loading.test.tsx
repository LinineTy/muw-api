// @muw-owned
import { cleanup, render, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { AppLoading } from '@/components/app-loading'
import { useAppLoadingGate } from '@/hooks/use-app-loading-gate'
import {
  APP_LOADING_TIMING,
  msUntilLettersGone,
  msUntilRoundGone,
  splashContinuationVisible,
  splashLetterDelayMs,
  splashRoundPhaseMs,
  type SplashRound,
} from '@/lib/app-loading'

const LETTERS = 11
// 一轮 = 首字起浮 → 末字淡出完成（150 + 10×40 + 420 + 900 + 300 = 2170）
const ROUND_MS =
  APP_LOADING_TIMING.showDelayMs +
  (LETTERS - 1) * APP_LOADING_TIMING.staggerMs +
  APP_LOADING_TIMING.riseMs +
  APP_LOADING_TIMING.holdMs +
  APP_LOADING_TIMING.outMs

/** 容差：`performance.now()` 在断言之间会走几毫秒 */
function expectNear(actual: number, expected: number, tolerance = 50) {
  expect(Math.abs(actual - expected)).toBeLessThanOrEqual(tolerance)
}

function setSplashRound(round: SplashRound | undefined) {
  ;(window as unknown as { __muwSplash?: SplashRound }).__muwSplash = round
}

function addInlineSplash() {
  const splash = document.createElement('div')
  splash.id = 'app-loading'
  document.body.appendChild(splash)
}

function roundPlayedAgo(ms: number): SplashRound {
  return {
    letterCount: LETTERS,
    startedAt: performance.now() - ms,
    reduced: false,
  }
}

beforeEach(() => {
  setSplashRound(undefined)
  document.getElementById('app-loading')?.remove()
})

afterEach(() => {
  cleanup()
  setSplashRound(undefined)
  document.getElementById('app-loading')?.remove()
})

describe('msUntilRoundGone', () => {
  it('轮播中:等到当前这一轮全部消失,而不是从挂载那一刻重算一整轮', () => {
    expectNear(msUntilRoundGone(roundPlayedAgo(1000), LETTERS), ROUND_MS - 1000)
  })

  it('第二轮里同样按相位算(取模,不是只看第一轮)', () => {
    const second = 1000 + APP_LOADING_TIMING.cycleMs
    expectNear(
      msUntilRoundGone(roundPlayedAgo(second), LETTERS),
      ROUND_MS - 1000
    )
  })

  it('落在两轮之间的空白停顿里:立刻放行(屏上没有动画可截断)', () => {
    expect(msUntilRoundGone(roundPlayedAgo(ROUND_MS + 200), LETTERS)).toBe(0)
  })

  it('量不到首屏那一轮时退化成整轮时长', () => {
    expect(msUntilRoundGone(null, LETTERS)).toBe(ROUND_MS)
  })

  it('减少动效:按最短留屏时长从首帧起算', () => {
    const round: SplashRound = { ...roundPlayedAgo(200), reduced: true }
    expectNear(
      msUntilRoundGone(round, LETTERS),
      APP_LOADING_TIMING.reducedMotionHoldMs - 200
    )
  })
})

describe('msUntilLettersGone（按字自身的动画进度量）', () => {
  it('占位不在屏上时返回 null（交给调用方兜底）', () => {
    expect(msUntilLettersGone()).toBeNull()
  })

  it('字没有动画（减少动效 / 环境不支持）时返回 null', () => {
    document.body.innerHTML =
      '<div id="app-loading"><span class="brand"><span>M</span></span></div>'
    expect(msUntilLettersGone()).toBeNull()
  })
})

describe('splashLetterDelayMs', () => {
  it('接着首屏那一轮的相位走(负延迟),两份占位才是同一轮', () => {
    addInlineSplash()
    setSplashRound(roundPlayedAgo(500))
    expectNear(splashRoundPhaseMs() ?? -1, 500)
    expectNear(splashLetterDelayMs(0), APP_LOADING_TIMING.showDelayMs - 500)
    expectNear(
      splashLetterDelayMs(2),
      APP_LOADING_TIMING.showDelayMs + 2 * APP_LOADING_TIMING.staggerMs - 500
    )
  })

  it('没有进行中的首屏轮次时从 0 起按 150ms + 40ms/字 排', () => {
    expect(splashLetterDelayMs(3)).toBe(
      APP_LOADING_TIMING.showDelayMs + 3 * APP_LOADING_TIMING.staggerMs
    )
  })
})

describe('切回首页(无内联占位)', () => {
  it('没有内联占位在屏上时相位为空:新的挂载从 0 起播,不从半途接上', () => {
    // 几小时前那一轮的时钟还在 window 上,但首屏占位早撤了
    setSplashRound(roundPlayedAgo(APP_LOADING_TIMING.cycleMs * 40 + 1700))
    expect(splashRoundPhaseMs()).toBeNull()
    expect(splashLetterDelayMs(0)).toBe(APP_LOADING_TIMING.showDelayMs)
  })

  it('闸门不再白等一轮:内容就绪即可放行', () => {
    const { result } = renderHook(() => useAppLoadingGate(true))
    expect(result.current).toBe(true)
  })

  it('首屏那一轮还在屏上时仍然要等这一轮走完', async () => {
    addInlineSplash()
    // 这一轮只剩 ~100ms 就全部消失
    setSplashRound(roundPlayedAgo(ROUND_MS - 100))
    const { result } = renderHook(() => useAppLoadingGate(true))
    expect(result.current).toBe(false)
    await waitFor(() => expect(result.current).toBe(true), { timeout: 2000 })
  })
})

describe('splashContinuationVisible', () => {
  it('首屏内联占位还在屏上 = 接续', () => {
    const splash = document.createElement('div')
    splash.id = 'app-loading'
    document.body.appendChild(splash)
    expect(splashContinuationVisible()).toBe(true)
  })

  it('首屏那份已经撤了 = 不是接续', () => {
    expect(splashContinuationVisible()).toBe(false)
  })
})

describe('AppLoading', () => {
  it('轮播没有终态:过了一轮再渲染也不许冻住(不再有静态落定)', () => {
    // 首屏那一轮已经绕过去好几轮了
    setSplashRound(roundPlayedAgo(APP_LOADING_TIMING.cycleMs * 2 + 700))
    const { container, rerender } = render(<AppLoading name='muwtest字母' />)
    rerender(<AppLoading name='muwtest字母' />)

    const letters = Array.from(
      container.querySelectorAll<HTMLElement>('.app-loading-letter')
    )
    expect(letters.length).toBe(Array.from('muwtest字母').length)
    for (const letter of letters) {
      // 每个字都还在轮播里（有 animation-delay），不是「animation: none 的静态定格」
      expect(letter.style.animationDelay).toMatch(/ms$/)
    }
  })

  it('重渲染不改变 animation-delay:相位只在挂载时取一次', async () => {
    // 首屏那一轮跑在中途
    setSplashRound(roundPlayedAgo(400))
    const { container, rerender } = render(<AppLoading name='muwtest字母' />)
    const readDelays = () =>
      Array.from(
        container.querySelectorAll<HTMLElement>('.app-loading-letter')
      ).map((letter) => letter.style.animationDelay)

    const first = readDelays()
    expect(first[0]).not.toBe('')

    // 等一段时间再触发重渲染：若每次渲染都现取相位,这里的延迟会整块平移,
    // 运行中的动画随之跳到另一个相位 —— 就是「交接时闪现一个不动的站点名」。
    await new Promise((resolve) => setTimeout(resolve, 120))
    rerender(<AppLoading name='muwtest字母' />)

    expect(readDelays()).toEqual(first)
  })
})
