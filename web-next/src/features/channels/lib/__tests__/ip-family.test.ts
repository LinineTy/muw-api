// @muw-owned
import { describe, expect, it } from 'vitest'

import {
  CHANNEL_FORM_DEFAULT_VALUES,
  buildSettingJSON,
  normalizeIpFamily,
  transformChannelToFormDefaults,
} from '../channel-form'

const channelWithSetting = (setting: string) =>
  ({
    id: 1,
    type: 1,
    name: 'x',
    base_url: '',
    key: '',
    models: '',
    setting,
    channel_info: {},
  }) as never

describe('ip_family（出站协议族偏好）', () => {
  it('只认四种组合，其余一律当"不干预"', () => {
    expect(normalizeIpFamily('prefer_v4')).toBe('prefer_v4')
    expect(normalizeIpFamily('only_v6')).toBe('only_v6')
    expect(normalizeIpFamily('auto')).toBe('')
    expect(normalizeIpFamily(undefined)).toBe('')
  })

  it('默认（不干预）不写进 setting JSON', () => {
    const json = JSON.parse(
      buildSettingJSON({ ...CHANNEL_FORM_DEFAULT_VALUES })
    )
    expect(json.ip_family).toBeUndefined()
  })

  it('选了偏好就写进 setting JSON', () => {
    const json = JSON.parse(
      buildSettingJSON({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        ip_family: 'prefer_v6',
      })
    )
    expect(json.ip_family).toBe('prefer_v6')
  })

  it('从存量渠道读回偏好', () => {
    const values = transformChannelToFormDefaults(
      channelWithSetting(JSON.stringify({ ip_family: 'only_v4' }))
    )
    expect(values.ip_family).toBe('only_v4')
  })

  it('存量渠道里的未知值读成不干预', () => {
    const values = transformChannelToFormDefaults(
      channelWithSetting(JSON.stringify({ ip_family: 'weird' }))
    )
    expect(values.ip_family).toBe('')
  })
})
