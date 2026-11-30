import { describe, expect, it } from 'vitest'

import { endpointAvailability, RELAY_ENDPOINTS } from '@/lib/endpoints'

describe('endpointAvailability', () => {
  it('treats every endpoint as open when status carries no endpoints field', () => {
    const result = endpointAvailability({})
    for (const endpoint of RELAY_ENDPOINTS) {
      expect(result[endpoint.id]).toBe(true)
    }
  })

  it('reads the boolean flags from status', () => {
    const result = endpointAvailability({ endpoints: { audio: false } })
    expect(result.audio).toBe(false)
    expect(result.images).toBe(true)
  })

  it('accepts the nested data payload of older clients', () => {
    const result = endpointAvailability({
      data: { endpoints: { misc: false } },
    })
    expect(result.misc).toBe(false)
  })
})
