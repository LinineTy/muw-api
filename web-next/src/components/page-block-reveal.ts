// @muw-owned

/**
 * 壳内窗口首帧的"面板逐块入场"。
 *
 * 块的唯一契约是 `data-page-block`（Card / 数据表格 / 卡片视图的卡 / 页面标题 /
 * 工具栏 / 手写面板根节点）。按 DOM 顺序给块写 40ms 递增的 `--page-block-delay`，
 * 动画由 styles/index.css 提供；入场窗口内新挂载的块（懒加载、卡片视图切换）接着排队。
 *
 * 页面还在出加载占位（`[data-slot=skeleton]`）时不急着入场：占位的淡入会把真正的
 * 入场动画盖掉，所以等占位退场后再排。没有块的页面取第一层子元素；块覆盖不到一半
 * 内容时整页作为一个块，避免"只动一半"。
 */
const SELECTOR = '[data-page-block]'

const MIN_COVERAGE = 0.55

const STEP = 50

const MAX_STAGGER = 10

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

/** 单链 wrapper 一路下钻，找到真正并排的那一层 */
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

function hasSkeleton(root: HTMLElement): boolean {
  return Boolean(root.querySelector("[data-slot='skeleton']"))
}

/** 页面内容可能是懒加载的，挂载后最多追 ~2s 等面板出现 */
export function schedulePageBlockReveal(root: HTMLElement): () => void {
  let frame = 0
  let attempts = 0
  let doneTimer = 0
  let observer: MutationObserver | null = null
  const startedAt = performance.now()
  let lastAssignAt = startedAt

  const tick = () => {
    let blocks = topLevelBlocks(root).filter(
      (node) => node.getAttribute('data-page-block') !== 'header'
    )

    // 还在出加载占位：等它退场，别给占位排入场动画
    const waitingForContent =
      blocks.length === 0 && hasSkeleton(root) && attempts < 120
    if ((blocks.length === 0 && attempts++ < 40) || waitingForContent) {
      if (waitingForContent) attempts++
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
    // 第一个块（工具栏/标题下的第一行）先出，后面的块从 90ms 之后才起，
    // 不要跟它挤在同一拍
    let nextIndex = 0

    const assign = (node: HTMLElement) => {
      if (node.getAttribute('data-page-block') === 'header') return
      if (node.style.getPropertyValue('--page-block-delay')) return
      const index = nextIndex++
      const delay =
        index === 0
          ? baseDelay
          : baseDelay + 90 + Math.min(index - 1, MAX_STAGGER) * STEP
      node.style.setProperty('--page-block-delay', `${delay}ms`)
      lastAssignAt = performance.now()
    }

    blocks.forEach(assign)

    // 入场窗口内新挂载的块接着排队（懒加载的卡片、切换卡片视图）
    observer = new MutationObserver(() => {
      for (const node of topLevelBlocks(root)) {
        assign(node)
      }
    })
    observer.observe(root, { childList: true, subtree: true })

    // 入场窗口结束后打标：之后再挂载的块不再重播（切 tab、翻页、补数据都不闪）。
    // 必须等最后一块的动画跑完再打标，否则规则一撤动画会被掐断、元素跳一下。
    let finished = false
    const finish = () => {
      if (finished) return
      finished = true
      observer?.disconnect()
      observer = null
      root.setAttribute('data-page-blocks', 'done')
    }
    const maybeFinish = () => {
      if (finished) return
      const elapsed = performance.now() - startedAt
      const busy = performance.now() - lastAssignAt < 700
      if ((hasSkeleton(root) || busy) && elapsed < 4000) {
        doneTimer = window.setTimeout(maybeFinish, 250)
        return
      }
      finish()
    }
    doneTimer = window.setTimeout(maybeFinish, 700)
  }

  frame = requestAnimationFrame(tick)
  return () => {
    cancelAnimationFrame(frame)
    observer?.disconnect()
    window.clearTimeout(doneTimer)
  }
}
