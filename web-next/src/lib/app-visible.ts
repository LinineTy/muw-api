// @muw-owned

/**
 * 「屏幕真正看得见了」的唯一信号。
 *
 * 所有入场动效（整页 / 窗口内的块 / 桌面图标）都挂在 `html[data-app-visible]` 下
 * （见 styles/index.css）。原因：首屏占位是不透明的一整层，如果动画按元素挂载时间
 * 起跑，就会整段演在占位背后 —— 而占位撤场要等「当前这一轮逐字动画走完」，
 * 加载快慢不同 ⇒ 用户看到的就是「有时候有、有时候没有」。
 *
 * 放行时机：
 * - 首屏：占位开始淡出的那一刻（此时屏上已经没有字，底色正在透出去）；
 * - 没有占位（已撤过占位的导航、窗口内的页面）：立刻放行。
 *
 * ⚠️ 兜底 5s：任何路径都没放行（占位被异常移除、脚本报错）时强制放行。
 * 入场动画都以「透明首帧」开始，不放行意味着内容永远停在首帧 —— 这不是锦上添花，
 * 是防止整页看不见的安全阀。
 */
const ATTR = 'data-app-visible'
const FALLBACK_MS = 5000

let visible = false

function reveal() {
  if (visible) return
  visible = true
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute(ATTR, '')
  }
}

/** 屏上内容已经可看（或即将可看）：放行入场动画 */
export function markAppVisible(): void {
  if (visible) return
  if (typeof window === 'undefined') return
  // 与占位淡出同一帧也没问题：两者都是合成层动画，透视关系天然对。
  reveal()
}

export function isAppVisible(): boolean {
  return visible
}

if (typeof window !== 'undefined') {
  window.setTimeout(reveal, FALLBACK_MS)
}
