import type { TFunction } from 'i18next'
// @muw-owned
import { describe, expect, it } from 'vitest'

import {
  formatWindowDuration,
  formatWindowPeriod,
  windowAllowanceLabel,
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
