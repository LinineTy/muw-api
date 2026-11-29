// @muw-owned
// 主题 → iframe(营销页主题/自定义首页) 的变量桥。
//
// 主题跑在 sandbox iframe 里(opaque origin),父页面读不到它的 DOM,反过来它也只能
// 通过 postMessage 拿信息。这里把当前主题解析成一组 CSS 变量与元信息，加载时与每次
// 主题切换后都推一次；主题侧监听 `new-api-theme` 消息即可跟随站点配色。
import { readCachedStatus } from '@/lib/status-query'

export type ThemeBridgeTokens = {
  type: 'new-api-theme'
  version: 1
  mode: 'light' | 'dark'
  preset: string
  font: string
  radius: string
  vars: Record<string, string>
  /** 站点名与图标：沙箱 iframe 读不到 /api/status，只能由父页面补。 */
  site: ThemeBridgeSite
}

export type ThemeBridgeSite = {
  name: string
  logo: string
  /** 站点页脚文本（系统设置 → 页脚），主题可以直接拿来渲染。 */
  footer: string
}

/** 站点名/图标取自已缓存的站点状态；没有缓存时给空串，主题自己兜底。 */
function readSiteInfo(): ThemeBridgeSite {
  const status = readCachedStatus()
  const name =
    typeof status?.system_name === 'string' ? status.system_name.trim() : ''
  const logo = typeof status?.logo === 'string' ? status.logo.trim() : ''
  // 缓存里存的是 /api/status 原始响应（snake_case），不是映射后的配置对象。
  const footer =
    typeof status?.footer_html === 'string' ? status.footer_html.trim() : ''
  return { name, logo, footer }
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
  // 预设 / 字体 / 圆角这些主题轴写在 <body> 的 data-theme-* 上，配色变量也由
  // `[data-theme-preset=…]`、`body[data-theme-radius=…]` 覆盖在 body 上；从 <html>
  // 读只能拿到 :root 的默认色板（选了预设在 iframe 里仍是默认蓝）。
  const themed = document.body ?? root
  const style = getComputedStyle(themed)
  const vars: Record<string, string> = {}
  for (const name of BRIDGE_VARS) {
    const value = style.getPropertyValue(name).trim()
    if (value) vars[name] = value
  }
  return {
    type: 'new-api-theme',
    version: 1,
    mode: root.classList.contains('dark') ? 'dark' : 'light',
    preset: themed.dataset.themePreset ?? '',
    font: themed.dataset.themeFont ?? '',
    radius: vars['--radius'] ?? '',
    vars,
    site: readSiteInfo(),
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
      // 地址解析不了就别投递，别退回 '*' 把站点配色发给任意源。
      return
    }
  } else if (/^\/\//.test(src)) {
    try {
      targetOrigin = new URL(`${window.location.protocol}${src}`).origin
    } catch {
      return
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
 * 深浅色 class 写在 <html>，预设 / 字体 / 圆角 / 密度写在 <body>，两处都要听；
 * 主题切换不通知任何组件，用 MutationObserver 兜住。
 */
export function observeThemeChanges(onChange: () => void): () => void {
  if (typeof MutationObserver === 'undefined') return () => {}
  const observer = new MutationObserver(onChange)
  const options: MutationObserverInit = {
    attributes: true,
    attributeFilter: [
      'class',
      'style',
      'data-theme-preset',
      'data-theme-font',
      'data-theme-radius',
      'data-theme-scale',
    ],
  }
  observer.observe(document.documentElement, options)
  if (document.body) observer.observe(document.body, options)
  return () => observer.disconnect()
}
