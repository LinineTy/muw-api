import type { TFunction } from 'i18next'
// @muw-owned
import { describe, expect, it } from 'vitest'

import {
  formatWindowDuration,
  formatWindowPeriod,
  nextWindowBoundary,
  windowAllowanceLabel,
  windowRowLabel,
} from '@/features/subscriptions/lib/format'

/** 只做 {{x}} 替换的假 t：本文件只验措辞拼装，不验具体语言的译文。 */
const t = ((key: string, opts?: Record<string, unknown>) => {
  if (!opts) return key
  return Object.entries(opts).reduce(
    (out, [k, v]) => out.replace(new RegExp(`{{${k}}}`, 'g'), String(v)),
    key
  )
}) as unknown as TFunction

describe('窗口时长的措辞', () => {
  it('时长窗口保持原样', () => {
    expect(formatWindowDuration({ unit: 'hour', value: 6 }, t)).toBe('6 hours')
    expect(formatWindowDuration({ unit: 'week', value: 1 }, t)).toBe('1 week')
  })

  // 回归：period 单位以前落到 default 返回空串，目录/卡片拼出来就是裸数字
  // （"6 小时 20 / 1 周 100 / 240"），看着像漏了单位。
  it('当期上限窗口有自己的名字，不是空串', () => {
    expect(formatWindowDuration({ unit: 'period', value: 1 }, t)).toBe(
      'Billing period'
    )
    expect(formatWindowPeriod({ unit: 'period', value: 1 }, t)).toBe(
      'every Billing period'
    )
  })

  it('额度短语按窗口类型分三态', () => {
    const plan = {
      reset_windows: '[]',
      duration_unit: 'month',
      duration_value: 1,
    } as const
    expect(
      windowAllowanceLabel(
        { unit: 'period', value: 1, limit: 240 },
        plan,
        '240',
        t
      )
    ).toBe('240 per billing period')
    expect(
      windowAllowanceLabel(
        { unit: 'week', value: 1, limit: 100 },
        plan,
        '100',
        t
      )
    ).toBe('100 every week')
  })
})

describe('窗口行的标题', () => {
  // 回归：封顶以前会把标题换成「总上限」，用户看到的是套餐周期被改掉了。
  // 封顶只表示本订阅期内不再重置（用行上的沙漏图标表达），名字必须保持原周期。
  it('时长窗口永远显示自己的周期，不因封顶改名', () => {
    expect(windowRowLabel({ unit: 'hour', value: 6 }, t)).toBe(
      'every 6 hours'
    )
    expect(windowRowLabel({ unit: 'week', value: 1 }, t)).toBe('every week')
    expect(windowRowLabel({ unit: 'month', value: 12 }, t)).toBe(
      'every 12 months'
    )
  })

  it('当期上限窗口固定叫当期上限', () => {
    expect(windowRowLabel({ unit: 'period', value: 1 }, t)).toBe(
      'Current period cap'
    )
  })
})

describe('窗口时间的顺延', () => {
  const base = 1790000000

  // 订阅结束早于下一条边界时，后端把 next_reset_at 存 0；展示仍要按窗口自己的
  // 节奏给出时间（厂商常规做法），不能因此不显示。
  it('时长窗口按自身节奏给出下一次重置', () => {
    expect(nextWindowBoundary(base, { unit: 'hour', value: 6 })).toBe(
      base + 6 * 3600
    )
    expect(nextWindowBoundary(base, { unit: 'week', value: 1 })).toBe(
      base + 7 * 86400
    )
    expect(nextWindowBoundary(base, { unit: 'day', value: 2 })).toBe(
      base + 2 * 86400
    )
  })

  it('未开始或不合法时给 0', () => {
    expect(nextWindowBoundary(0, { unit: 'hour', value: 6 })).toBe(0)
    expect(nextWindowBoundary(base, { unit: 'hour', value: 0 })).toBe(0)
    expect(nextWindowBoundary(base, { unit: 'period', value: 1 })).toBe(0)
  })
})
