// @muw-owned

/**
 * 壳内窗口首帧的"面板逐块入场"。
 *
 * 块的契约是 `data-page-block`：Card / 数据表格 / 页面标题由原语自带；
 * 历史手写面板（bg-card / surface-panel + rounded-*）由这里的视觉特征兜底识别。
 * 识别出的块按 DOM 顺序写 `--page-block-delay`，动画由 styles/index.css 提供。
 *
 * 一个块都没有的页面（聊天、纯表单）退回整块入场，不要出现"内容在、块不动"。
 */
const HEURISTIC = [
  "[data-slot='card']",
  "[class*='bg-card'][class*='rounded-']",
  "[class*='surface-panel'][class*='rounded-']",
].join(', ')

const SELECTOR = `[data-page-block], ${HEURISTIC}`

/** 只在页面内容内部判断嵌套：窗口外壳也可能命中 surface，不能算进去 */
function isNested(node: HTMLElement, root: HTMLElement): boolean {
  let parent = node.parentElement
  while (parent && parent !== root) {
    if (parent.matches(SELECTOR)) return true
    parent = parent.parentElement
  }
  return false
}

/** 页面内容可能是懒加载的，挂载后最多追 ~40 帧等面板出现 */
export function schedulePageBlockReveal(root: HTMLElement): () => void {
  let frame = 0
  let attempts = 0
  let doneTimer = 0

  const tick = () => {
    const nodes = Array.from(
      root.querySelectorAll<HTMLElement>(SELECTOR)
    ).filter((node) => !isNested(node, root))

    if (nodes.length === 0 && attempts++ < 40) {
      frame = requestAnimationFrame(tick)
      return
    }

    const blocks = nodes.filter(
      (node) => node.getAttribute('data-page-block') !== 'header'
    )

    if (blocks.length === 0) {
      root.setAttribute('data-page-reveal', 'whole')
    } else {
      // 表格页的分页/合计在窗口 footer（不在内容树里），延迟入场会让它先孤零零出现；
      // 这类页面从 0ms 起，跟 footer 同一拍。
      const baseDelay = root.querySelector("[data-page-block='table']")
        ? 0
        : 220
      blocks.forEach((node, index) => {
        node.style.setProperty(
          '--page-block-delay',
          `${baseDelay + Math.min(index, 5) * 45}ms`
        )
      })
    }

    // 入场窗口结束后打标：之后再挂载的卡片不再重播（切 tab、翻页、补数据都不闪）
    doneTimer = window.setTimeout(() => {
      root.setAttribute('data-page-blocks', 'done')
    }, 1200)
  }

  frame = requestAnimationFrame(tick)
  return () => {
    cancelAnimationFrame(frame)
    window.clearTimeout(doneTimer)
  }
}
