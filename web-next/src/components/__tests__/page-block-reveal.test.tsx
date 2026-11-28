// @muw-owned
import { afterEach, describe, expect, it, vi } from 'vitest'

import { schedulePageBlockReveal } from '@/components/page-block-reveal'

function mount(markup: string): HTMLElement {
  const root = document.createElement('div')
  root.innerHTML = markup
  document.body.appendChild(root)
  return root
}

function delayOf(node: Element): string {
  return (node as HTMLElement).style.getPropertyValue('--page-block-delay')
}

function nextFrames(count = 1): Promise<void> {
  return new Promise((resolve) => {
    const step = (left: number) => {
      if (left <= 0) {
        resolve()
        return
      }
      requestAnimationFrame(() => step(left - 1))
    }
    step(count)
  })
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('schedulePageBlockReveal', () => {
  it('按 DOM 顺序排队，嵌套块由外层带着动', () => {
    const root = mount(`
      <div data-page-block="header"></div>
      <div data-page-block=""><div data-page-block=""></div></div>
      <div data-page-block="toolbar"></div>
    `)
    const stop = schedulePageBlockReveal(root)
    const blocks = root.querySelectorAll('[data-page-block]')

    expect(delayOf(blocks[0])).toBe('180ms')
    expect(delayOf(blocks[1])).toBe('225ms')
    // 嵌套块不单独排队，跟着外层一起动
    expect(delayOf(blocks[2])).toBe('')
    expect(delayOf(blocks[3])).toBe('270ms')

    stop()
  })

  it('还在加载占位时先不排队，内容到了再排', async () => {
    const root = mount('<div data-slot="skeleton"></div>')
    const stop = schedulePageBlockReveal(root)

    expect(delayOf(root.firstElementChild!)).toBe('')

    root.innerHTML = '<div data-page-block=""></div>'
    await nextFrames(2)

    expect(delayOf(root.firstElementChild!)).toBe('180ms')
    stop()
  })

  it('队列跑完打 done，之后挂载的块不再排队', () => {
    vi.useFakeTimers()
    const root = mount(
      '<div data-page-block=""></div><div data-page-block=""></div>'
    )
    const stop = schedulePageBlockReveal(root)
    expect(root.getAttribute('data-page-blocks')).toBe(null)

    // 最后一块 = 180 + 45 起始 + 320 时长，再留 80ms 余量
    vi.advanceTimersByTime(180 + 45 + 320 + 90)
    expect(root.getAttribute('data-page-blocks')).toBe('done')

    const late = document.createElement('div')
    late.setAttribute('data-page-block', '')
    root.appendChild(late)
    expect(delayOf(late)).toBe('')

    stop()
  })
})
