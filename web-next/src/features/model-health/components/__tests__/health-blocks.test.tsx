// @muw-owned
import { render, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { layoutStrip } from '../../lib/strip-layout'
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

// 命中区（外层，含色块两侧各 1px 的热区）
function hits(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-health-block]')]
}

// 可见色块（内层，真正上色的那 3px）
function cells(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-health-cell]')]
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
  it('没记录的桶不画色块（露出底槽），热区仍在', () => {
    render(
      <HealthBlocks
        buckets={[
          bucket({ test_count: 0, success_count: 0, upstream_error_count: 0 }),
        ]}
      />
    )
    expect(cells()).toHaveLength(0)
    expect(hits()).toHaveLength(1)
  })

  it('全成功的桶走到绿端', () => {
    render(
      <HealthBlocks
        buckets={[bucket({ success_count: 4, upstream_error_count: 0 })]}
      />
    )
    expect(cells()[0].style.background).toContain('var(--success) 100%')
  })

  it('全失败的桶走到红端', () => {
    render(
      <HealthBlocks
        buckets={[bucket({ success_count: 0, upstream_error_count: 4 })]}
      />
    )
    expect(cells()[0].style.background).toContain('var(--destructive) 100%')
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
    expect(cells()[0].style.background).toBe('var(--warning)')
  })

  it('命中区比色块宽（空隙也归热区）', () => {
    render(<HealthBlocks buckets={[bucket()]} />)
    const [hit] = hits()
    expect(hit).toBeTruthy()
    // 色块画在命中区中间，外层带着两侧热区（细版：3px 色块 + 1px 空隙）
    expect(hit.className).toContain('w-[4px]')
    expect(cells()).toHaveLength(1)
    expect(cells()[0].className).toContain('w-[3px]')
  })

  it('悬停给出该桶的时间段、次数与成功率', async () => {
    render(<HealthBlocks buckets={[bucket()]} />)

    await userEvent.hover(hits()[0])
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
    await userEvent.hover(hits()[0])
    const text = await tooltipText()
    expect(text).toMatch(/No data|无数据/)
  })
})

// 回归网：条子必须铺满容器宽度、最新一格贴右边缘（jsdom 无布局，只能锁算法）
describe('layoutStrip 条子铺满', () => {
  it('桶数少于一屏放得下时，均分铺满而不是固定 4px 留白', () => {
    // 636px 放得下 159 格，实际 145 个桶 ⇒ 每格 636/145，整条正好 636
    const { count, blockWidth } = layoutStrip(636, 145)
    expect(count).toBe(145)
    expect(count * blockWidth).toBeCloseTo(636, 5)
    expect(blockWidth).toBeGreaterThan(4)
  })

  it('桶数多于一屏放得下时，按标称 4px 取整格数', () => {
    const { count, blockWidth } = layoutStrip(636, 300)
    expect(count).toBe(159)
    expect(blockWidth).toBeCloseTo(636 / 159, 5)
    expect(count * blockWidth).toBeCloseTo(636, 5)
    expect(count * blockWidth).toBeLessThanOrEqual(636 + 1e-9)
  })

  it('宽度还没测出来时退回标称 4px、只画一格', () => {
    expect(layoutStrip(0, 10)).toEqual({ count: 1, blockWidth: 4 })
  })

  it('没有桶时不画', () => {
    expect(layoutStrip(636, 0).count).toBe(0)
  })
})
