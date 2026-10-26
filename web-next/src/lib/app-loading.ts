// @muw-owned
import { readCachedStatus } from '@/lib/status-query'

/**
 * 加载占位(站点名逐字上浮 → 逐字消失 → 停顿 → 下一轮)的共享定义:时序常量 + 站点名来源。
 *
 * 同一套视觉有三处实现,改一处要同步另外两处:
 * 1. `web-next/index.html` 内联的 `#app-loading`(打包产物之前就要能画出来,样式只能内联)
 * 2. `src/components/app-loading.tsx`(React 侧,样式在 `src/styles/index.css`)
 * 3. `src/routes/__root.tsx`(路由 idle 后按时序撤下占位)
 *
 * 一轮 = 全部字浮起 → 逐字淡出消失。之后到下一轮之间是一段空白停顿。
 * 撤占位只认「当前这一轮已经全部消失」,不在浮起或消失的半途抽走。
 */
export const APP_LOADING_TIMING = {
  /** 占位本身淡入前的延迟 */
  showDelayMs: 150,
  /** 字与字之间错开(浮起、消失共用) */
  staggerMs: 40,
  /** 单个字浮起 */
  riseMs: 420,
  /** 全部浮起后停留 */
  holdMs: 900,
  /** 单个字淡出消失 */
  outMs: 300,
  /**
   * 一轮的总周期(含末尾的空白停顿)。
   * ⚠️ CSS keyframes 的百分比是按它写的:改这里必须同步
   * `index.html` 的内联样式与 `src/styles/index.css`。
   */
  cycleMs: 3000,
  /** 占位整体淡出(撤下时) */
  fadeMs: 420,
  /**
   * 系统要求「减少动效」时没有逐字动画可等，但站点名也不能一闪而过 ——
   * 至少留这么久再撤(否则就是维护者看到的「闪进」)。
   */
  reducedMotionHoldMs: 900,
} as const

/**
 * 内联占位(index.html)在浏览器里量到的这一轮真实起止。
 *
 * ⚠️ 动画的时钟从「浏览器第一次渲染占位」开始，而 `performance.now()` 从导航开始 ——
 * 冷加载时两者差上百毫秒到一秒多。撤占位必须以这里为准，不能拿 `performance.now()`
 * 直接减一轮时长，否则这一轮会被截断。
 */
export type SplashRound = {
  letterCount: number
  /** 首帧时刻(ms, performance.now() 口径)，null = 还没画 */
  startedAt: number | null
  /** 系统要求减少动效(无逐字动画) */
  reduced: boolean
}

export function readSplashRound(): SplashRound | null {
  if (typeof window === 'undefined') return null
  const round = (window as unknown as { __muwSplash?: SplashRound }).__muwSplash
  return round && typeof round.letterCount === 'number' ? round : null
}

/**
 * 一轮里「全部字浮起并逐一消失」需要多久(相对首帧;不含随后的空白停顿)。
 *
 * 用来守住首屏:路由就绪也不许半途抽走占位,必须等当前这一轮走完
 * (否则就是「字刚浮一半就进去了」)。名字越长每字错开得越开,一轮越久。
 */
export function appLoadingCycleMs(letterCount: number): number {
  const letters = Math.max(1, letterCount)
  return (
    APP_LOADING_TIMING.showDelayMs +
    (letters - 1) * APP_LOADING_TIMING.staggerMs +
    APP_LOADING_TIMING.riseMs +
    APP_LOADING_TIMING.holdMs +
    APP_LOADING_TIMING.outMs
  )
}

/**
 * 距离「当前这一轮全部消失」还有多久。
 *
 * - 正处在浮起/停留/消失的半途 → 等到这一轮走完;
 * - 已经落在两轮之间的空白里 → 0(屏上什么都没演,立刻放行不会截断任何动画);
 * - 减少动效 / 还没量到首帧 → 退化成整轮时长。
 */
export function msUntilRoundGone(
  round: SplashRound | null,
  letterCount: number,
  now: number = typeof performance !== 'undefined' ? performance.now() : 0
): number {
  const letters = Math.max(1, letterCount)
  const full = appLoadingCycleMs(letters)
  if (!round) return full
  if (round.reduced) {
    return Math.max(
      0,
      (round.startedAt ?? 0) + APP_LOADING_TIMING.reducedMotionHoldMs - now
    )
  }
  if (round.startedAt === null) return full
  if (now < round.startedAt) return full
  const phase = (now - round.startedAt) % APP_LOADING_TIMING.cycleMs
  return phase < full ? full - phase : 0
}

/**
 * 距离「屏上这些字全部消失」还有多久（毫秒）；量不到返回 null。
 *
 * ⚠️ 为什么不用时钟算（`msUntilRoundGone`）：那条路依赖「动画起始时刻」的推算，而真实
 * 起点受字体/CSS 到货、rAF 起算点影响，能差出一两百毫秒。差的这一段正好落在撤场的
 * 420ms 淡出里 —— 用户看到的就是「底色已经透了，字还在飘」。这里直接问浏览器每个字
 * 当前跑到哪一帧（WAAPI），缺口是最小值而不是估算值。
 *
 * 判据与 keyframes 对齐：一轮里 54% 是消失段结束，超过 54% 的字在本轮已不可见。
 * 还没浮起的字（进度 < 14%）也要算进来 —— 否则撤场瞬间它会冒出来，再随底色一起消失。
 */
export function msUntilLettersGone(): number | null {
  if (typeof document === 'undefined') return null
  const splash = document.getElementById('app-loading')
  if (!splash) return null
  const letters = Array.from(
    splash.querySelectorAll<HTMLElement>('.brand span')
  )
  if (letters.length === 0) return null
  const goneAt = 0.54
  let hold = 0
  for (const letter of letters) {
    const animations = letter.getAnimations?.() ?? []
    if (animations.length === 0) return null // 无动画（减少动效/环境不支持）→ 交给时钟兜底
    const animation = animations[0]
    const timing = animation.effect?.getComputedTiming()
    const progress = timing?.progress
    if (typeof progress !== 'number') return null
    if (progress >= goneAt) continue // 本轮已消失
    const duration = Number(timing?.duration)
    const cycle =
      Number.isFinite(duration) && duration > 0
        ? duration
        : APP_LOADING_TIMING.cycleMs
    const remaining = (goneAt - progress) * cycle
    if (remaining > hold) hold = remaining
  }
  return Math.round(hold)
}

/** 站点名:优先已缓存的后台配置,其次页面标题(与 index.html 的取法一致) */
export function appLoadingBrandName(): string {
  const cached = readCachedStatus()?.system_name
  if (typeof cached === 'string' && cached.trim()) return cached.trim()
  if (typeof document !== 'undefined' && document.title) return document.title
  return 'Muw API'
}

/**
 * 首屏那份内联占位是否还在屏上。
 *
 * 应用内部再渲染同一个占位时（如首页内容未就绪），要判断这份占位是**接续**首屏
 * 那一屏（名字此刻已经在屏上），还是一次新的出现：
 *   - 还在屏上 → 浮层必须直接以不透明就位，且不淡入（淡入 = 名字先淡出再淡入，闪一下）；
 *   - 已经不在了（首屏占位已撤 / os 窗体里根本没有）→ 正常淡入。
 *
 * ⚠️ 不要用「这一轮播完了没有」来判断：现在是轮播，每一轮结束后立刻接下一轮，
 * 不存在"播完就静止"的终态。
 */
export function splashContinuationVisible(): boolean {
  if (typeof document === 'undefined') return false
  return document.getElementById('app-loading') !== null
}

/**
 * 首屏那一轮已经播了多久(相对它的起算点,取模到一个周期)。
 *
 * ⚠️ React 里再画一份占位时,它自己的动画是从「挂载这一刻」开始算的,而撤占位的
 * 闸门是照着内联占位的时钟算的 —— 两份时钟不一致,应用挂载得快时内联那份还在半途,
 * React 这份却从头浮一遍、还没浮完就被抽走,看上去就是「播了一半就进去了」。
 * 拿这个相位给 React 那份算负延迟,两份就是同一轮,谁也不吃亏。
 *
 * 没有正在进行的首屏轮次(窗口内页面 / 减少动效 / 还没量到首帧)时返回 null。
 */
export function splashRoundPhaseMs(): number | null {
  // ⚠️ 只有首屏那份内联占位**还在屏上**时,相位才有意义。
  // 应用内从别的页面切回首页是全新的挂载,`window.__muwSplash` 还是几小时前那一轮:
  // 沿用它会从任意相位接上 —— 名字一出现就是整块浮好的,只演后半段(没有入场)。
  if (!splashContinuationVisible()) return null
  const round = readSplashRound()
  if (!round || round.reduced || round.startedAt === null) return null
  const now = typeof performance !== 'undefined' ? performance.now() : 0
  const elapsed = now - round.startedAt
  if (elapsed < 0) return 0
  return elapsed % APP_LOADING_TIMING.cycleMs
}

/**
 * 单个字的 animation-delay:有进行中的首屏轮次就接着它的相位走(负数 = 从中途开始),
 * 否则从 0 起按 150ms + 40ms/字 排。
 *
 * ⚠️ `phase` 必须由调用方在**挂载时**取一次并一直传回来,不要每次渲染现取
 * （`splashRoundPhaseMs()` 每次都读当前时间）：animation-delay 一变，运行中的
 * 无限动画就会跳到另一个相位，肉眼看到的就是「交接那一瞬整块名字突然出现、然后不动」
 * —— 正是首页占位淡出那 300ms 里闪的那一下。
 */
export function splashLetterDelayMs(
  index: number,
  phase?: number | null
): number {
  const base =
    APP_LOADING_TIMING.showDelayMs + index * APP_LOADING_TIMING.staggerMs
  const offset = phase === undefined ? splashRoundPhaseMs() : phase
  return offset === null ? base : base - offset
}
