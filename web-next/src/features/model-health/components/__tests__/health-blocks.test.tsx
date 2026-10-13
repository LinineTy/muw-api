// @muw-owned
import { render, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { TrendBucket } from '../../types'
import { HealthBlocks } from '../health-blocks'

function bucket(over: Partial<TrendBucket> = {}): TrendBucket {
  return {
    start: 1789890000,
    test_count: 4,
    success_count: 3,
    client_error_count: 0,
    upstream_error_count: 1,
    moderation_count: 0,
    avg_response_time: 120,
    ...over,
  }
}

function blocks(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-health-block]')]
}

// 弹层由 Base UI 渲染，未就绪时带 aria-hidden ⇒ 用 data-slot 直接取文本
async function tooltipText(): Promise<string> {
  const node = await waitFor(() => {
    const el = document.querySelector('[data-slot="tooltip-content"]')
    if (!el) throw new Error('tooltip 没打开')
    return el as HTMLElement
  })
  return node.textContent ?? ''
}

// ⚠️ jsdom 里容器宽度为 0 ⇒ 每屏只画得下 1 格，逐色单独渲染
describe('HealthBlocks 时间分桶条带', () => {
  it('没记录的桶走灰块', () => {
    render(
      <HealthBlocks
        buckets={[
          bucket({ test_count: 0, success_count: 0, upstream_error_count: 0 }),
        ]}
      />
    )
    // 没有内联背景 ⇒ 交给 className 的灰
    expect(blocks()[0].style.background).toBe('')
  })

  it('全成功的桶走到绿端', () => {
    render(
      <HealthBlocks
        buckets={[bucket({ success_count: 4, upstream_error_count: 0 })]}
      />
    )
    expect(blocks()[0].style.background).toContain('var(--success) 100%')
  })

  it('全失败的桶走到红端', () => {
    render(
      <HealthBlocks
        buckets={[bucket({ success_count: 0, upstream_error_count: 4 })]}
      />
    )
    expect(blocks()[0].style.background).toContain('var(--destructive) 100%')
  })

  it('只有请求侧错误的桶给中性黄（不进渠道成功率的分母）', () => {
    render(
      <HealthBlocks
        buckets={[
          bucket({
            test_count: 2,
            success_count: 0,
            upstream_error_count: 0,
            client_error_count: 2,
          }),
        ]}
      />
    )
    expect(blocks()[0].style.background).toBe('var(--warning)')
  })

  it('悬停给出该桶的时间段、次数与成功率', async () => {
    render(<HealthBlocks buckets={[bucket()]} />)

    await userEvent.hover(blocks()[0])
    const text = await tooltipText()
    expect(text).toContain('75.0%')
    expect(text).toContain('120ms')
    // 时间段（单桶时桶宽未知，退化为只给起点）
    expect(text).toMatch(/\d{1,2}:\d{2}/)
  })

  it('空桶的悬停文案是「无数据」', async () => {
    render(
      <HealthBlocks
        buckets={[
          bucket({ test_count: 0, success_count: 0, upstream_error_count: 0 }),
        ]}
      />
    )
    await userEvent.hover(blocks()[0])
    const text = await tooltipText()
    expect(text).toMatch(/No data|无数据/)
  })
})
