// @muw-owned

import { describe, expect, test } from 'vitest'

import { describeUserAgent } from '../user-agent'

describe('describeUserAgent', () => {
  test('浏览器取主版本并带上平台', () => {
    expect(
      describeUserAgent(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36'
      )
    ).toBe('Chrome 141 · Windows')
  })

  test('Edge 先于 Chrome 命中，不会被 Chrome 抢走', () => {
    expect(
      describeUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0'
      )
    ).toBe('Edge 140 · macOS')
  })

  test('脚本客户端只留工具名与主版本', () => {
    expect(describeUserAgent('curl/8.5.0')).toBe('curl 8')
    expect(describeUserAgent('python-requests/2.32.3')).toBe(
      'python-requests 2'
    )
  })

  test('认不出来的长串截断到 40 字符', () => {
    const weird = 'x'.repeat(60)
    expect(describeUserAgent(weird)).toBe(`${'x'.repeat(40)}…`)
  })

  test('空值返回空串', () => {
    expect(describeUserAgent('')).toBe('')
    expect(describeUserAgent(undefined)).toBe('')
  })
})
