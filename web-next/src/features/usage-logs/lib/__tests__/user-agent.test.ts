// @muw-owned

import { describe, expect, test } from 'vitest'

import { describeUserAgent } from '../user-agent'

describe('describeUserAgent', () => {
  test('浏览器显示名字与平台，不带版本号', () => {
    expect(
      describeUserAgent(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36'
      )
    ).toBe('Chrome · Windows')
  })

  test('Edge 先于 Chrome 命中，不会被 Chrome 抢走', () => {
    expect(
      describeUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0'
      )
    ).toBe('Edge · macOS')
  })

  test('同一家族的写法归并成一个名字：claude-cli 与 claude-code 都是 Claude Code', () => {
    expect(describeUserAgent('claude-cli/2.1.149 (external, cli)')).toBe(
      'Claude Code'
    )
    expect(describeUserAgent('claude-code/2.0.1')).toBe('Claude Code')
  })

  test('Codex CLI 的 TUI 版本也归到 Codex CLI', () => {
    expect(
      describeUserAgent(
        'codex-tui/0.167.0 (Mac OS 15.3.2; arm64) iTerm.app/3.6.9 (codex-tui; 0.167.0)'
      )
    ).toBe('Codex CLI')
  })

  test('Kelivo 是 Flutter 客户端，不会被当成 Dart', () => {
    expect(describeUserAgent('Kelivo/1.9.0 (Dart:io)')).toBe('Kelivo')
  })

  test('Electron 客户端排在浏览器之前：Cursor 不会被认成 Chrome', () => {
    expect(
      describeUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36 Cursor/0.42.3'
      )
    ).toBe('Cursor · macOS')
  })

  test('SDK 的两种写法归并：OpenAI/Python 与 openai-python', () => {
    expect(describeUserAgent('OpenAI/Python 2.15.0')).toBe('OpenAI Python')
    expect(describeUserAgent('openai-python/1.2.3')).toBe('OpenAI Python')
    expect(describeUserAgent('Anthropic/Python 0.40.0')).toBe(
      'Anthropic Python'
    )
  })

  test('脚本与自建工具只留名字', () => {
    expect(describeUserAgent('Go-http-client/2.0')).toBe('Go http')
    expect(describeUserAgent('curl/8.5.0')).toBe('curl')
    expect(describeUserAgent('python-requests/2.32.3')).toBe('python-requests')
  })

  test('DeepSeek Harness 带 URL 与 profile 段，仍归并成名字', () => {
    expect(
      describeUserAgent(
        'deepseek-harness/0.2.2-rc.3 (+https://github.com/deepseek-ai/deepseek-harness) dsh-profile/desktop'
      )
    ).toBe('DeepSeek Harness')
  })

  test('认不出来的 UA 不回落到原始串，只留平台', () => {
    expect(describeUserAgent('x'.repeat(60))).toBe('')
    expect(describeUserAgent(`${'x'.repeat(10)} (Windows NT 10.0)`)).toBe(
      'Windows'
    )
  })

  test('空值返回空串', () => {
    expect(describeUserAgent('')).toBe('')
    expect(describeUserAgent(undefined)).toBe('')
    expect(describeUserAgent(null)).toBe('')
  })
})
