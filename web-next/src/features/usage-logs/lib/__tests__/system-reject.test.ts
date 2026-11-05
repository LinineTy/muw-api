// @muw-owned
import { describe, expect, it } from 'vitest'

import { getSystemRejectKind } from '../system-reject'

describe('getSystemRejectKind', () => {
  it('returns null for upstream errors and plain logs', () => {
    expect(getSystemRejectKind(null)).toBeNull()
    expect(getSystemRejectKind({})).toBeNull()
    expect(
      getSystemRejectKind({
        error_code: 'bad_response_status_code',
        status_code: 500,
      })
    ).toBeNull()
  })

  it('splits system rejections by error_code', () => {
    expect(
      getSystemRejectKind({
        system_reject: true,
        error_code: 'rate_limit_exceeded',
      })
    ).toBe('rate_limit')
    expect(
      getSystemRejectKind({
        system_reject: true,
        error_code: 'model_unavailable',
      })
    ).toBe('model_unavailable')
    expect(
      getSystemRejectKind({
        system_reject: true,
        error_code: 'get_channel_failed',
      })
    ).toBe('no_channel')
    expect(getSystemRejectKind({ system_reject: true })).toBe('blocked')
  })

  it('marks context window and pre-consume rejections', () => {
    expect(getSystemRejectKind({ context_window_exceeded: true })).toBe(
      'context_window'
    )
    expect(getSystemRejectKind({ pre_consume_failed: true })).toBe(
      'insufficient_quota'
    )
    expect(getSystemRejectKind({ no_channel_selected: true })).toBe(
      'no_channel'
    )
  })
})
