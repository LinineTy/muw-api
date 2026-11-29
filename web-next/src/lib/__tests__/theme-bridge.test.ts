// @muw-owned
import { afterEach, describe, expect, it, vi } from 'vitest'

import { observeThemeChanges, readThemeTokens } from '../theme-bridge'

// 主题轴（预设 / 字体 / 圆角）写在 <body> 的 data-theme-* 上，配色变量也由 body 上的
// 选择器覆盖：从 <html> 读会拿到 :root 的默认色板，选预设在 iframe 里仍是默认蓝。
describe('theme bridge', () => {
  afterEach(() => {
    document.documentElement.className = ''
    document.body.removeAttribute('data-theme-preset')
    document.body.removeAttribute('data-theme-font')
  })

  it('reads the preset and font from the body', () => {
    document.documentElement.classList.add('dark')
    document.body.setAttribute('data-theme-preset', 'rose-garden')
    document.body.setAttribute('data-theme-font', 'serif')

    const tokens = readThemeTokens()
    expect(tokens.mode).toBe('dark')
    expect(tokens.preset).toBe('rose-garden')
    expect(tokens.font).toBe('serif')
  })

  it('carries the site name from the cached status', () => {
    window.localStorage.setItem(
      'status',
      JSON.stringify({
        system_name: '  Muw API  ',
        logo: 'https://example.test/logo.png',
      })
    )
    try {
      const tokens = readThemeTokens()
      expect(tokens.site.name).toBe('Muw API')
      expect(tokens.site.logo).toBe('https://example.test/logo.png')
    } finally {
      window.localStorage.removeItem('status')
    }
  })

  it('notices a preset switch written to the body', async () => {
    const onChange = vi.fn()
    const stop = observeThemeChanges(onChange)
    try {
      document.body.setAttribute('data-theme-preset', 'lake-view')
      await new Promise((resolve) => setTimeout(resolve, 0))
      expect(onChange).toHaveBeenCalled()
    } finally {
      stop()
    }
  })
})
