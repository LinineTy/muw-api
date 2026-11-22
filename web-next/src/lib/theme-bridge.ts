// @muw-owned
// 主题 → iframe(营销页主题/自定义首页) 的变量桥。
//
// 主题跑在 sandbox iframe 里(opaque origin),父页面读不到它的 DOM,反过来它也只能
// 通过 postMessage 拿信息。这里把当前主题解析成一组 CSS 变量与元信息，加载时与每次
// 主题切换后都推一次；主题侧监听 `new-api-theme` 消息即可跟随站点配色。
export type ThemeBridgeTokens = {
  type: 'new-api-theme'
  version: 1
  mode: 'light' | 'dark'
  preset: string
  font: string
  radius: string
  vars: Record<string, string>
}

/** 与主题系统共用同一批变量名（见 styles/theme-presets.css 与 theme.css）。 */
const BRIDGE_VARS = [
  '--primary',
  '--primary-foreground',
  '--background',
  '--foreground',
  '--card',
  '--card-foreground',
  '--muted',
  '--muted-foreground',
  '--border',
  '--accent',
  '--accent-foreground',
  '--radius',
] as const

export function readThemeTokens(): ThemeBridgeTokens {
  const root = document.documentElement
  const style = getComputedStyle(root)
  const vars: Record<string, string> = {}
  for (const name of BRIDGE_VARS) {
    const value = style.getPropertyValue(name).trim()
    if (value) vars[name] = value
  }
  return {
    type: 'new-api-theme',
    version: 1,
    mode: root.classList.contains('dark') ? 'dark' : 'light',
    preset: root.dataset.themePreset ?? '',
    font: root.dataset.themeFont ?? '',
    radius: vars['--radius'] ?? '',
    vars,
  }
}

/** 把当前主题推给 iframe；主题侧监听 `new-api-theme` 消息。 */
export function postThemeTokens(frame: HTMLIFrameElement | null) {
  if (!frame?.contentWindow) return
  // srcdoc 主题是不透明源，只能用 '*'；外链首页按它自己的源投递，不把站点配色发给任意站点。
  let targetOrigin = '*'
  const src = frame.getAttribute('src') ?? ''
  if (/^https?:/i.test(src)) {
    try {
      targetOrigin = new URL(src).origin
    } catch {
      targetOrigin = '*'
    }
  }
  try {
    frame.contentWindow.postMessage(readThemeTokens(), targetOrigin)
  } catch {
    // iframe 正在导航时可能拒绝投递；下次主题变化或加载完成会再发一次。
  }
}

/**
 * 监听主题变化（class/style/data-theme-* 属性）。
 * 主题切换只改 documentElement 的属性，不会通知任何组件，用 MutationObserver 兜住。
 */
export function observeThemeChanges(onChange: () => void): () => void {
  if (typeof MutationObserver === 'undefined') return () => {}
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: [
      'class',
      'style',
      'data-theme-preset',
      'data-theme-font',
      'data-theme-radius',
    ],
  })
  return () => observer.disconnect()
}
