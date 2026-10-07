// @muw-owned

import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, test } from 'vitest'

import type { PolicyEvent } from '../api'
import { PolicyDecisionRecord } from '../decision-record'

afterEach(cleanup)

const attemptEvent = (patch: Partial<PolicyEvent> = {}): PolicyEvent => ({
  attempt: 1,
  elapsed_ms: 9,
  decision: {
    action: 'attempt',
    reason: 'channel_selected',
    source: 'routing',
  },
  ...patch,
})

describe('PolicyDecisionRecord', () => {
  test('shows the account an attempt was routed to', () => {
    render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            channel_id: 75,
            account_id: 12,
            account_name: 'glm-main',
          }),
        ]}
      />
    )
    expect(screen.getByText(/glm-main \(#12\)/)).toBeInTheDocument()
  })

  test('falls back to the bare account id when the name is missing', () => {
    render(
      <PolicyDecisionRecord
        events={[attemptEvent({ channel_id: 75, account_id: 12 })]}
      />
    )
    expect(screen.getByText(/#12/)).toBeInTheDocument()
  })

  test('leaves the account suffix off for channels serving their own keys', () => {
    render(<PolicyDecisionRecord events={[attemptEvent({ channel_id: 75 })]} />)
    expect(screen.queryByText(/#12/)).toBeNull()
    expect(screen.queryByText(/glm-main/)).toBeNull()
  })
})
