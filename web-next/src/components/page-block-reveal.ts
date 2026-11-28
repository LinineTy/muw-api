// @muw-owned

/**
 * 壳内窗口首帧的"面板逐块入场"：给页面里识别出的面板按 DOM 顺序写错峰延迟。
 *
 * 面板没有统一标记，按视觉表面识别：Card 原语，以及手写面板
 * （bg-card / bg-[var(--surface-panel)] + rounded-*）；嵌在 Card 里的不重复入场。
 * 延迟写在 --page-block-delay 上，动画本身由 styles/index.css 的
 * [data-page-enter='app'] 规则提供。
 */
const SURFACE_SELECTOR = [
  "[data-slot='card']",
  "[class*='bg-card'][class*='rounded-']",
  "[class*='surface-panel'][class*='rounded-']",
].join(', ')

const SELECTOR = `:is(${SURFACE_SELECTOR}):not(:where([data-slot='card'] *))`

/** 页面内容可能是懒加载的，挂载后最多追 ~40 帧等面板出现 */
export function schedulePageBlockReveal(root: HTMLElement): () => void {
  let frame = 0
  let attempts = 0

  const tick = () => {
    const nodes = root.querySelectorAll<HTMLElement>(SELECTOR)
    if (nodes.length === 0 && attempts++ < 40) {
      frame = requestAnimationFrame(tick)
      return
    }
    nodes.forEach((node, index) => {
      node.style.setProperty(
        '--page-block-delay',
        `${220 + Math.min(index, 5) * 45}ms`
      )
    })
  }

  frame = requestAnimationFrame(tick)
  // 入场窗口结束后打标：之后再挂载的卡片不再重播（切 tab、翻页、补数据都不闪）
  const done = window.setTimeout(() => {
    root.setAttribute('data-page-blocks', 'done')
  }, 1200)
  return () => {
    cancelAnimationFrame(frame)
    window.clearTimeout(done)
  }
}
