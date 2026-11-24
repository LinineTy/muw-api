// @muw-owned
import { describe, expect, test } from 'vitest'

import {
  readAccountKeyless,
  writeAccountKeyless,
  writeAccountProbeInterval,
  writeAccountProxy,
} from './setting'

describe('account keyless setting', () => {
  test('round-trips and keeps sibling keys', () => {
    let setting = writeAccountProxy('', 'http://127.0.0.1:7890')
    setting = writeAccountProbeInterval(setting, '15')
    setting = writeAccountKeyless(setting, true)

    expect(readAccountKeyless(setting)).toBe(true)
    expect(JSON.parse(setting)).toMatchObject({
      proxy: 'http://127.0.0.1:7890',
      probe_interval_min: 15,
      keyless: true,
    })

    setting = writeAccountKeyless(setting, false)
    expect(readAccountKeyless(setting)).toBe(false)
    expect(JSON.parse(setting).keyless).toBeUndefined()
    expect(JSON.parse(setting).proxy).toBe('http://127.0.0.1:7890')
  })

  test('treats missing or malformed settings as keyed', () => {
    expect(readAccountKeyless(undefined)).toBe(false)
    expect(readAccountKeyless('not-json')).toBe(false)
    expect(readAccountKeyless('{"keyless":"true"}')).toBe(false)
  })
})
