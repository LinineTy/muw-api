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
    expect(screen.getByText('glm-main (#12)')).toBeInTheDocument()
  })

  test('falls back to the bare account id when the name is missing', () => {
    render(
      <PolicyDecisionRecord
        events={[attemptEvent({ channel_id: 75, account_id: 12 })]}
      />
    )
    expect(screen.getByText('#12')).toBeInTheDocument()
  })

  test('leaves the account row off for channels serving their own keys', () => {
    render(<PolicyDecisionRecord events={[attemptEvent({ channel_id: 75 })]} />)
    expect(screen.queryByText('#12')).toBeNull()
    expect(screen.queryByText(/glm-main/)).toBeNull()
  })

  // 多秘钥账户：第几把 + 尾号要一起出现，否则认不出"这次打的是哪一把"。
  test('shows which key of a multi-key account was used', () => {
    render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            channel_id: 75,
            channel_name: 'glm-main',
            key_index: 2,
            key_hint: '…a1b2',
          }),
        ]}
      />
    )
    expect(screen.getByText('#2 …a1b2')).toBeInTheDocument()
    expect(screen.getByText('glm-main #75')).toBeInTheDocument()
  })

  test('renders the error code, error source and remaining budget', () => {
    render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            attempt: 2,
            channel_id: 75,
            status: 429,
            error_code: 'rate_limit_exceeded',
            error_source: 'upstream',
            budget_left: 1,
            health: 'unchanged',
            decision: {
              action: 'failure',
              reason: 'upstream_failure',
              source: 'upstream',
            },
          }),
        ]}
      />
    )
    expect(screen.getByText('rate_limit_exceeded')).toBeInTheDocument()
    expect(screen.getByText('Remaining retries：')).toBeInTheDocument()
    expect(screen.getByText('HTTP 429')).toBeInTheDocument()
  })

  // 选路跳过（冷却 / 余量规则 / 无可用渠道）以前在时间轴上完全空白。
  test('renders routing skips with their reason', () => {
    render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            channel_id: 88,
            channel_name: 'backup',
            decision: {
              action: 'skip',
              reason: 'channel_cooling_down',
              source: 'routing',
            },
          }),
        ]}
      />
    )
    expect(
      screen.getByText(/Channel is cooling down after rate limits/)
    ).toBeInTheDocument()
    expect(screen.getByText('backup #88')).toBeInTheDocument()
  })

  test('shows how long the rate-limit backoff waited', () => {
    render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            attempt: 1,
            backoff_ms: 620,
            decision: {
              action: 'retry',
              reason: 'retry_status_matched',
              source: 'global',
            },
          }),
        ]}
      />
    )
    expect(screen.getByText('620 ms')).toBeInTheDocument()
  })

  // 一行一条「项目：内容」，不再用 · 把渠道、状态码、额度拼成一行。
  test('lists one field per line instead of joining them', () => {
    const { container } = render(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            channel_id: 75,
            channel_name: 'glm-main',
            key_index: 2,
            key_hint: '…a1b2',
            status: 429,
          }),
        ]}
      />
    )
    expect(container.textContent).not.toContain('·')
    expect(screen.getByText('Channel：')).toBeInTheDocument()
    expect(screen.getByText('Key：')).toBeInTheDocument()
    expect(screen.getByText('Status：')).toBeInTheDocument()
  })
})
