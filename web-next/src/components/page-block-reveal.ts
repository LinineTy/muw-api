// @muw-owned

/**
 * 壳内内容的「逐块入场」。
 *
 * 块的唯一契约是 `data-page-block`（Card / 数据表格 / 卡片视图的卡 / 页面标题 /
 * 工具栏 / 手写面板根节点）。这里只负责按 DOM 顺序给顶层块写 `--page-block-delay`，
 * 动画本身在 styles/index.css（`page-block-in`）。
 *
 * 三条边界：
 * - 只给顶层块排队：嵌套块跟着外层一起动，不再多演一遍；
 * - 队列跑完（最后一块动画结束）立刻打 `data-page-blocks='done'`，之后挂载的块
 *   不再重播 —— 切 tab、翻页、补数据都不闪；
 * - 页面还在出加载占位（`[data-slot=skeleton]`）且一个块都没有时，最多等 2s 再排队，
 *   别把占位本身当成内容演一遍。等不到就什么都不做（内容直接出现，不硬编一段动画）。
 *
 * ⚠️ 调用点必须在 paint 之前（useLayoutEffect）：动画在元素插入的那一帧就开始，
 * 延迟晚一帧写进去，前几块会先按 0ms 起跑再被拽回去，看着就是抖一下。
 * ⚠️ 起跑点由 `html[data-app-visible]` 决定（见 lib/app-visible.ts），不是这里：
 * 首屏占位还盖着屏幕时动画不该开始。
 */
const SELECTOR = '[data-page-block]'

/** 相邻块的间隔：越小越像一起淡入，越大越像排队 */
const STEP = 45

/**
 * 首块延迟：窗口自己有 200ms 的缩放 + 450ms 的淡入。紧贴着 0ms 起跑，块的
 * 上移会被窗口放大时的位移抵消（看起来什么都没动）；让窗框先落，内容再逐块进场。
 */
const BASE_DELAY = 180

/** 错峰档数上限：块再多也只在这么多档内排完 */
const MAX_STAGGER = 8

/** 单块动画时长，与 index.css 的 --motion-dur-block 对齐 */
const BLOCK_DURATION = 320

/** 等页面从加载占位切到真实内容的上限 */
const CONTENT_WAIT = 2000

/** 只在页面内容内部判断嵌套：窗口外壳也可能命中，不能算进去 */
function isNested(node: HTMLElement, root: HTMLElement): boolean {
  let parent = node.parentElement
  while (parent && parent !== root) {
    if (parent.hasAttribute('data-page-block')) return true
    parent = parent.parentElement
  }
  return false
}

function topLevelBlocks(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(SELECTOR)).filter(
    (node) => !isNested(node, root)
  )
}

/** 是否还有本规则装上的动画在跑（撤规则会掐断动画、元素跳一下） */
function entranceRunning(blocks: HTMLElement[]): boolean {
  return blocks.some((node) =>
    (node.getAnimations?.() ?? []).some(
      (animation) =>
        animation instanceof CSSAnimation &&
        animation.animationName === 'page-block-in' &&
        animation.playState === 'running'
    )
  )
}

export function schedulePageBlockReveal(root: HTMLElement): () => void {
  let frame = 0
  let doneTimer = 0
  let observer: MutationObserver | null = null
  let disposed = false
  const startedAt = performance.now()

  /** 已排过的块跳过（重排/补挂载都不重播） */
  const assign = (node: HTMLElement, index: number) => {
    if (node.style.getPropertyValue('--page-block-delay')) return
    node.style.setProperty(
      '--page-block-delay',
      `${BASE_DELAY + Math.min(index, MAX_STAGGER) * STEP}ms`
    )
  }

  const settle = (blocks: HTMLElement[]) => {
    blocks.forEach(assign)

    // 入场窗口内新挂载的块接着排队（懒加载的卡片、切换卡片视图）
    observer = new MutationObserver(() => {
      topLevelBlocks(root).forEach(assign)
    })
    observer.observe(root, { childList: true, subtree: true })

    const lastDelay =
      BASE_DELAY + Math.min(blocks.length - 1, MAX_STAGGER) * STEP
    const markDone = (extra = 0) => {
      if (disposed) return
      if (entranceRunning(blocks) && extra < 1200) {
        doneTimer = window.setTimeout(() => markDone(extra + 80), 80)
        return
      }
      observer?.disconnect()
      observer = null
      root.setAttribute('data-page-blocks', 'done')
    }
    doneTimer = window.setTimeout(markDone, lastDelay + BLOCK_DURATION + 80)
  }

  const tick = () => {
    if (disposed) return
    const blocks = topLevelBlocks(root)
    const waitingForContent =
      blocks.length === 0 &&
      Boolean(root.querySelector("[data-slot='skeleton']")) &&
      performance.now() - startedAt < CONTENT_WAIT
    if (waitingForContent) {
      frame = requestAnimationFrame(tick)
      return
    }
    if (blocks.length > 0) settle(blocks)
  }

  // 已经在的内容立刻排队（paint 之前写入延迟）；还没有内容才需要等下一帧
  const initial = topLevelBlocks(root)
  if (initial.length > 0) settle(initial)
  else frame = requestAnimationFrame(tick)

  return () => {
    disposed = true
    cancelAnimationFrame(frame)
    observer?.disconnect()
    observer = null
    window.clearTimeout(doneTimer)
  }
}
