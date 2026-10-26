// @muw-owned
import { useEffect } from 'react'

import { extractWallpaperHue } from '@/lib/glass-accent-hue'
import {
  DEFAULT_GLASS_BLUR,
  DEFAULT_GLASS_BRIGHTNESS,
  DEFAULT_GLASS_MASK_OPACITY,
  useSystemConfigStore,
} from '@/stores/system-config-store'

/**
 * 把后台配置的全局背景图写到 body 内联 CSS 变量 --app-bg-photo。
 *
 * 玻璃预设(liquid-glass)的 --app-bg-image 会引用这个变量作为背景层:
 * 管理员配了图则盖在最上层,没配则解析为 none、回落 preset 自带的 aurora 渐变。
 * 非玻璃预设下 --app-bg-image 默认是 none,--app-bg-photo 不会被消费、无副作用。
 *
 * 同时写三个配套变量/标记:
 * - --app-bg-mask-opacity: 背景图遮罩强度(0~0.95),驯服明暗差异较大的照片;
 *   亮色模式用白色遮罩(把照片向白柔和、深色字更清晰)、暗色模式用黑色遮罩,
 *   颜色由 CSS 决定,这里只写强度。强度由管理员在"系统信息"里用滑块配置。
 * - --app-bg-brightness: 背景图整体亮度系数(0.5~1.2),与遮罩分开调节。
 * - --app-bg-blur: 背景图自身模糊强度(0~30px)。这个变量源自写死在
 *   body::before filter 链里的 blur(18px):把它参数化后,管理员把遮罩/亮度/
 *   模糊都调回中性档(0% / 100% / 0px)就能得到未处理的锐利原图。
 * - data-has-bg-photo: 有配图时挂到 body,通知 CSS 在照片层上方插入遮罩层;
 *   无配图时移除,避免遮罩压到 preset 自带的 aurora 渐变上。
 *
 * 写在根元素内联样式而非组件上,是为了避免 React 更新周期参与一次性的 CSS 变量写入
 * (背景图这组变量写 body;色相变量写 <html>,理由见下面那个 effect)。
 */
/** 首屏要用的色相缓存键；与 index.html 里读的那份必须是同一个字符串 */
const BG_HUE_CACHE_KEY = 'muw:bg-hue'

function toCssUrl(value: string | undefined): string {
  const trimmed = value?.trim()
  if (!trimmed) return 'none'
  // 管理员输入的 URL 走 background-image 不会执行脚本;仍转义引号/反斜杠防 CSS 注入。
  return `url("${trimmed.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}")`
}

/** 遮罩强度收敛到 [0, 0.95];非法值回落默认,保证 --app-bg-mask-opacity 永远可解析 */
function clampMaskOpacity(value: number | undefined): number {
  if (typeof value !== 'number' || Number.isNaN(value)) {
    return DEFAULT_GLASS_MASK_OPACITY
  }
  return Math.min(0.95, Math.max(0, value))
}

/** 亮度系数收敛到 [0.5, 1.2](对应滑块 50%~120%);非法值回落默认 */
function clampBrightness(value: number | undefined): number {
  if (typeof value !== 'number' || Number.isNaN(value)) {
    return DEFAULT_GLASS_BRIGHTNESS
  }
  return Math.min(1.2, Math.max(0.5, value))
}

/** 模糊强度收敛到 [0, 30](px);非法值回落默认 */
function clampBlur(value: number | undefined): number {
  if (typeof value !== 'number' || Number.isNaN(value)) {
    return DEFAULT_GLASS_BLUR
  }
  return Math.min(30, Math.max(0, value))
}

export function useAppBackground() {
  const backgroundImage = useSystemConfigStore(
    (state) => state.config.backgroundImage
  )
  const glassMaskOpacity = useSystemConfigStore(
    (state) => state.config.glassMaskOpacity
  )
  const glassBrightness = useSystemConfigStore(
    (state) => state.config.glassBrightness
  )
  const glassBlur = useSystemConfigStore((state) => state.config.glassBlur)
  const backgroundImageHue = useSystemConfigStore(
    (state) => state.config.backgroundImageHue
  )

  useEffect(() => {
    const body = document.body
    body.style.setProperty('--app-bg-photo', toCssUrl(backgroundImage))
    body.style.setProperty(
      '--app-bg-mask-opacity',
      String(clampMaskOpacity(glassMaskOpacity))
    )
    body.style.setProperty(
      '--app-bg-brightness',
      String(clampBrightness(glassBrightness))
    )
    body.style.setProperty('--app-bg-blur', `${clampBlur(glassBlur)}px`)
    if (backgroundImage?.trim()) {
      body.setAttribute('data-has-bg-photo', '')
    } else {
      body.removeAttribute('data-has-bg-photo')
    }
    return () => {
      body.style.removeProperty('--app-bg-photo')
      body.style.removeProperty('--app-bg-mask-opacity')
      body.style.removeProperty('--app-bg-brightness')
      body.style.removeProperty('--app-bg-blur')
      body.removeAttribute('data-has-bg-photo')
    }
  }, [backgroundImage, glassMaskOpacity, glassBrightness, glassBlur])

  /**
   * 琉璃主题的按钮色随壁纸色相走：把 --glass-primary-hue 写到 <html> 内联样式
   * （不是 body：首屏内联脚本涂色那一刻 body 可能还没解析出来），
   * 预设里的 --primary/--ring 用 var(--glass-primary-hue, 250) 消费它。
   * 取不到颜色（没配图 / 灰图 / 加载失败 / 跨域污染）就把变量摘掉，回落到默认蓝。
   * 壁纸换了（backgroundImage 变）自然重算；同一张图有缓存，不会重复解码。
   */
  useEffect(() => {
    // ⚠️ 写在 <html> 上而不是 <body>：首屏那份内联脚本(index.html)在 body 解析完、
    // 首帧之前就要把上次算好的色相涂上，只有 <html> 是那一刻一定存在的元素。
    const rootEl = document.documentElement
    const forget = () => {
      rootEl.style.removeProperty('--glass-primary-hue')
      try {
        window.localStorage.removeItem(BG_HUE_CACHE_KEY)
      } catch {
        /* 隐私模式拿不到 localStorage，忽略 */
      }
    }
    const remember = (hue: number) => {
      rootEl.style.setProperty('--glass-primary-hue', String(Math.round(hue)))
      // 存一份给下次首屏用：不然刷新时首帧还是默认蓝，等 /api/status 回来才变色。
      try {
        window.localStorage.setItem(BG_HUE_CACHE_KEY, String(Math.round(hue)))
      } catch {
        /* 同上 */
      }
    }

    const url = backgroundImage?.trim()
    if (!url) {
      forget()
      return
    }
    // 服务端在保存背景图时已经算好色相：直接用它，页面一渲染就是对的颜色，
    // 不会先闪一下默认蓝再变；只有旧数据没有色相时才回落到浏览器取色。
    if (
      typeof backgroundImageHue === 'number' &&
      Number.isFinite(backgroundImageHue) &&
      backgroundImageHue >= 0 &&
      backgroundImageHue < 360
    ) {
      remember(backgroundImageHue)
      return
    }
    let cancelled = false
    void (async () => {
      const hue = await extractWallpaperHue(url)
      if (cancelled) return
      if (hue == null) {
        forget()
        return
      }
      remember(hue)
    })()
    return () => {
      cancelled = true
      rootEl.style.removeProperty('--glass-primary-hue')
    }
  }, [backgroundImage, backgroundImageHue])
}
