// @muw-owned
import { describe, expect, it } from 'vitest'

import { normalizeUserSettings } from '../user-settings'

describe('normalizeUserSettings 通知方式', () => {
  it('多选：保留全部已选通道，notify_type 取第一项', () => {
    const form = normalizeUserSettings(
      JSON.stringify({ notify_types: ['bark', 'email'], notify_type: 'email' })
    )
    expect(form.notify_types).toEqual(['bark', 'email', 'web'])
    expect(form.notify_type).toBe('bark')
  })

  it('旧数据只有 notify_type：兜底成单元素列表', () => {
    const form = normalizeUserSettings(JSON.stringify({ notify_type: 'gotify' }))
    expect(form.notify_types).toEqual(['gotify', 'web'])
  })

  it('都没配：默认 email', () => {
    const form = normalizeUserSettings(JSON.stringify({}))
    expect(form.notify_types).toEqual(['email', 'web'])
  })

  it('丢弃非法通道', () => {
    const form = normalizeUserSettings(
      JSON.stringify({ notify_types: ['nope', 'web'] })
    )
    expect(form.notify_types).toEqual(['web'])
  })
})
