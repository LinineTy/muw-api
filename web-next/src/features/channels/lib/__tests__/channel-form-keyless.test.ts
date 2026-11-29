// @muw-owned
import { describe, expect, test } from 'vitest'

import { channelSchema } from '../../types'
import {
  buildSettingJSON,
  CHANNEL_FORM_DEFAULT_VALUES,
  transformChannelToFormDefaults,
  type ChannelFormValues,
} from '../channel-form'

function formWith(overrides: Partial<ChannelFormValues>): ChannelFormValues {
  return {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: 'keyless-channel',
    type: 1,
    models: 'deepseek-v4.1-flash',
    group: ['default'],
    status: 1,
    ...overrides,
  }
}

describe('channel keyless setting', () => {
  test('omits the flag when off', () => {
    const parsed = JSON.parse(buildSettingJSON(formWith({ keyless: false })))
    expect(parsed.keyless).toBeUndefined()
  })

  test('writes the flag when on', () => {
    const parsed = JSON.parse(buildSettingJSON(formWith({ keyless: true })))
    expect(parsed.keyless).toBe(true)
  })

  test('restores the flag from saved channel settings', () => {
    const channel = channelSchema.parse({
      id: 1,
      type: 1,
      key: '',
      status: 1,
      name: 'keyless-channel',
      created_time: 0,
      test_time: 0,
      response_time: 0,
      base_url: null,
      balance_updated_time: 0,
      setting: '{"keyless":true}',
    })
    expect(transformChannelToFormDefaults(channel).keyless).toBe(true)
  })
})
