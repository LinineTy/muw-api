// @muw-owned

import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import type { ReactElement } from 'react'
import { afterEach, describe, expect, test } from 'vitest'

import type { PolicyEvent } from '../api'
import { PolicyDecisionRecord } from '../decision-record'

afterEach(cleanup)

// 卡片默认收起：断言明细之前先把每一块展开。
function renderExpanded(ui: ReactElement) {
  const result = render(ui)
  for (const trigger of screen.getAllByRole('button')) {
    fireEvent.click(trigger)
  }
  return result
}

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
    renderExpanded(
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
    renderExpanded(
      <PolicyDecisionRecord
        events={[attemptEvent({ channel_id: 75, account_id: 12 })]}
      />
    )
    expect(screen.getByText('#12')).toBeInTheDocument()
  })

  test('leaves the account row off for channels serving their own keys', () => {
    renderExpanded(
      <PolicyDecisionRecord events={[attemptEvent({ channel_id: 75 })]} />
    )
    expect(screen.queryByText('#12')).toBeNull()
    expect(screen.queryByText(/glm-main/)).toBeNull()
  })

  // 多秘钥账户：第几把 + 尾号要一起出现，否则认不出"这次打的是哪一把"。
  test('shows which key of a multi-key account was used', () => {
    renderExpanded(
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
    renderExpanded(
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
    expect(screen.getByText(/rate_limit_exceeded/)).toBeInTheDocument()
    expect(screen.getByText('Remaining retries：')).toBeInTheDocument()
    expect(screen.getByText('HTTP 429')).toBeInTheDocument()
  })

  // 一次请求的重试过程：同一尝试的几条事件收进一张卡片，重试几次一眼可数。
  test('groups events of the same attempt into one card', () => {
    renderExpanded(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            attempt: 1,
            channel_id: 25,
            channel_name: 'primary',
            elapsed_ms: 92,
          }),
          attemptEvent({
            attempt: 1,
            channel_id: 25,
            channel_name: 'primary',
            status: 429,
            elapsed_ms: 996,
            decision: {
              action: 'failure',
              reason: 'upstream_failure',
              source: 'upstream',
            },
          }),
          attemptEvent({
            attempt: 2,
            channel_id: 102,
            channel_name: 'od',
            elapsed_ms: 1402,
          }),
          attemptEvent({
            attempt: 2,
            channel_id: 102,
            channel_name: 'od',
            elapsed_ms: 14972,
            decision: {
              action: 'stop',
              reason: 'stream_not_successful',
              source: 'system',
            },
          }),
        ]}
      />
    )

    expect(screen.getAllByText(/Attempt 1/)).toHaveLength(1)
    expect(screen.getAllByText(/Attempt 2/)).toHaveLength(1)
    // 同一次尝试的明细都在，且只渲染一遍
    expect(screen.getAllByText('HTTP 429')).toHaveLength(1)
    expect(screen.getAllByText('od #102').length).toBeGreaterThan(0)
  })

  // 后端 elapsed_ms 是「自请求开始」的累计值：单次尝试的耗时取差值，不能把组内各条相加。
  test('reports per-attempt duration as the delta between cumulative values', () => {
    const { container } = renderExpanded(
      <PolicyDecisionRecord
        events={[
          attemptEvent({
            attempt: 1,
            channel_id: 25,
            channel_name: 'primary',
            elapsed_ms: 92,
          }),
          attemptEvent({
            attempt: 1,
            channel_id: 25,
            channel_name: 'primary',
            elapsed_ms: 996,
            status: 429,
            decision: {
              action: 'failure',
              reason: 'upstream_failure',
              source: 'upstream',
            },
          }),
          attemptEvent({
            attempt: 2,
            channel_id: 102,
            channel_name: 'od',
            elapsed_ms: 1402,
          }),
          attemptEvent({
            attempt: 2,
            channel_id: 102,
            channel_name: 'od',
            elapsed_ms: 14972,
            decision: {
              action: 'stop',
              reason: 'stream_not_successful',
              source: 'system',
            },
          }),
        ]}
      />
    )
    // attempt 1: 0 → 996；attempt 2: 996 → 14972（相加会得到 16374）
    expect(container.textContent).toContain('996 ms')
    expect(container.textContent).toContain('13976 ms')
    expect(container.textContent).not.toContain('16374 ms')
  })

  // 选路跳过（冷却 / 余量规则 / 无可用渠道）以前在时间轴上完全空白。
  test('renders routing skips with their reason', () => {
    renderExpanded(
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
    renderExpanded(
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
    const { container } = renderExpanded(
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
