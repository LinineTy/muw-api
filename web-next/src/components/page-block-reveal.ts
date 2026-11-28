// @muw-owned

/**
 * 壳内窗口首帧的"面板逐块入场"。
 *
 * 块的唯一契约是 `data-page-block`（Card / 数据表格 / 页面标题 / 手写面板根节点）。
 * 按 DOM 顺序给块写 45ms 递增的 `--page-block-delay`，动画由 styles/index.css 提供；
 * 入场窗口内新挂载的块（懒加载数据）也会接着排队，不会挤在一起同时出现。
 *
 * 完全没有块时，取页面第一层子元素当块；块覆盖不到内容一半时，
 * 整页（第一层子元素）作为一个块入场——不会出现"只动一半"的割裂。
 */
const SELECTOR = '[data-page-block]'

const MIN_COVERAGE = 0.55

/** 只在页面内容内部判断嵌套：窗口外壳也可能命中 surface，不能算进去 */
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

/** 单链wrapper 一路下钻，找到真正并排的那一层 */
function pickFallbackBlocks(root: HTMLElement): HTMLElement[] {
  let container = root.firstElementChild as HTMLElement | null
  while (container && container.children.length === 1) {
    container = container.children[0] as HTMLElement
  }
  if (!container) return []
  const children = Array.from(container.children).filter(
    (node): node is HTMLElement => node instanceof HTMLElement
  )
  return children.length > 0 ? children : [container]
}

/** 页面内容可能是懒加载的，挂载后最多追 ~40 帧等面板出现 */
export function schedulePageBlockReveal(root: HTMLElement): () => void {
  let frame = 0
  let attempts = 0
  let doneTimer = 0
  let observer: MutationObserver | null = null

  const tick = () => {
    let blocks = topLevelBlocks(root).filter(
      (node) => node.getAttribute('data-page-block') !== 'header'
    )

    if (blocks.length === 0 && attempts++ < 40) {
      frame = requestAnimationFrame(tick)
      return
    }

    if (blocks.length === 0) {
      blocks = pickFallbackBlocks(root)
    }

    const contentHeight = root.clientHeight || 1
    const covered = blocks.reduce(
      (sum, node) => sum + node.getBoundingClientRect().height,
      0
    )

    // 覆盖不足时整页作为一个块（落在页面第一层子元素上）
    const wholeBlock =
      blocks.length > 1 && covered / contentHeight < MIN_COVERAGE
        ? root.firstElementChild
        : null
    if (wholeBlock instanceof HTMLElement) {
      wholeBlock.setAttribute('data-page-block', '')
    }

    // 表格页的分页/合计在窗口 footer（不在内容树里），延迟入场会让它先孤零零出现；
    // 这类页面从 0ms 起，跟 footer 同一拍。
    const baseDelay = root.querySelector("[data-page-block='table']") ? 0 : 220
    let nextIndex = 0

    const assign = (node: HTMLElement) => {
      if (node.getAttribute('data-page-block') === 'header') return
      node.style.setProperty(
        '--page-block-delay',
        `${baseDelay + Math.min(nextIndex++, 5) * 45}ms`
      )
    }

    blocks.forEach(assign)

    // 入场窗口内新挂载的块接着排队（懒加载的卡片不会全部挤在 220ms）
    observer = new MutationObserver(() => {
      for (const node of topLevelBlocks(root)) {
        if (node.style.getPropertyValue('--page-block-delay')) continue
        assign(node)
      }
    })
    observer.observe(root, { childList: true, subtree: true })

    // 入场窗口结束后打标：之后再挂载的卡片不再重播（切 tab、翻页、补数据都不闪）
    doneTimer = window.setTimeout(() => {
      observer?.disconnect()
      observer = null
      root.setAttribute('data-page-blocks', 'done')
    }, 1200)
  }

  frame = requestAnimationFrame(tick)
  return () => {
    cancelAnimationFrame(frame)
    observer?.disconnect()
    window.clearTimeout(doneTimer)
  }
}
