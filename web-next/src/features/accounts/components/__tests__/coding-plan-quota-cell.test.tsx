/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import {
  getAccountCodingPlanQuota,
  resetAccountCodingPlanCard,
} from '../../api'
import type { Account, AccountCodingPlanQuota } from '../../types'
import { CodingPlanQuotaCell } from '../coding-plan-quota-cell'

vi.mock('../../api', () => ({
  getAccountCodingPlanQuota: vi.fn(),
  resetAccountCodingPlanCard: vi.fn(),
}))

const account = {
  id: 7,
  coding_plan_provider: 'zhipu',
} as unknown as Account

function renderCell() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <CodingPlanQuotaCell account={account} autoRefresh={false} />
    </QueryClientProvider>
  )
}

const quota: AccountCodingPlanQuota = {
  success: true,
  level: 'Pro',
  queried_at: 1757000000,
  tiers: [
    {
      name: 'five_hour',
      utilization: 38,
      resets_at: '2026-08-24T18:00:00+08:00',
    },
    {
      name: 'monthly_limit',
      utilization: 12,
      resets_at: '2026-09-01T00:00:00+08:00',
    },
    {
      name: 'weekly_limit',
      utilization: 5,
      resets_at: '2026-08-26T00:00:00+08:00',
    },
  ],
}

describe('CodingPlanQuotaCell 余量详情', () => {
  beforeEach(() => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue(quota)
    vi.mocked(resetAccountCodingPlanCard).mockReset()
  })

  // 2026-09-13 反馈：重置时间原先只挂在 `title` 上（手机没有悬停 ⇒ 看不到）。
  // 现在点条条开**居中弹窗**，所有窗口的数据条与完整重置时间都在里面。
  it('点条条开居中弹窗，里面列出全部窗口的数据条', async () => {
    const user = userEvent.setup()
    renderCell()

    const bar = await screen.findByRole('button', {
      name: /5h · Remaining 62%/,
    })
    await user.click(bar)

    const dialog = await screen.findByRole('dialog')
    // 窗口名齐全
    expect(within(dialog).getAllByText('5h').length).toBeGreaterThan(0)
    expect(within(dialog).getByText('Monthly')).toBeInTheDocument()
    expect(within(dialog).getAllByText('Weekly').length).toBeGreaterThan(0)
    // 已使用口径
    expect(within(dialog).getByText('Used 38%')).toBeInTheDocument()
    expect(within(dialog).getByText('Used 12%')).toBeInTheDocument()
  })

  it('弹窗里的重置时间是完整时间（含年份），不是单元格里的紧凑格式', async () => {
    const user = userEvent.setup()
    renderCell()

    await user.click(
      await screen.findByRole('button', { name: /Monthly · Remaining 88%/ })
    )

    const dialog = await screen.findByRole('dialog')
    const resetLines = within(dialog).getAllByText(/^Reset /)
    expect(resetLines).toHaveLength(3)
    for (const line of resetLines) {
      expect(line).toHaveTextContent(/\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/)
    }
  })

  it('弹窗里也保留厂商原始数值（limit/remaining）', async () => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue({
      ...quota,
      tiers: [
        {
          name: 'five_hour',
          utilization: 40,
          resets_at: '2026-08-24T18:00:00+08:00',
          limit: 1000,
          remaining: 600,
        },
      ],
    })
    const user = userEvent.setup()
    renderCell()

    await user.click(
      await screen.findByRole('button', { name: /5h · Remaining 60%/ })
    )
    const dialog = await screen.findByRole('dialog')
    expect(
      within(dialog).getByText('Total 1000 · Remaining 600')
    ).toBeInTheDocument()
  })

  // 2026-09-21：credits 类厂商（Command Code）的额度是小数，DTO 也改成小数了 ⇒
  // 弹窗要照原样显示两位小数，而不是取整成 13 / 70。
  it('小数额度照原样显示（credits 类厂商）', async () => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue({
      ...quota,
      tiers: [
        {
          name: 'monthly_limit',
          utilization: 0.9,
          resets_at: '2026-10-21T07:47:30.000Z',
          limit: 70,
          remaining: 69.929046866,
          used: 0.070953134,
        },
      ],
    })
    const user = userEvent.setup()
    renderCell()

    await user.click(
      await screen.findByRole('button', { name: /Monthly · Remaining 99.1%/ })
    )
    const dialog = await screen.findByRole('dialog')
    expect(
      within(dialog).getByText('Total 70 · Remaining 69.93')
    ).toBeInTheDocument()
  })

  // 2026-09-21：窗口外的额外额度（额外购买 + 赠送）单独一行，画成进度条没意义。
  it('额外额度单独一行显示（购买 + 赠送）', async () => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue({
      ...quota,
      extra: { purchased: 12.5, free: 2.5 },
    })
    const user = userEvent.setup()
    renderCell()

    await user.click(
      await screen.findByRole('button', { name: /5h · Remaining 62%/ })
    )
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/Extra credits/)).toHaveTextContent(
      'Extra credits 15 · Purchased 12.50 · Free credits 2.50'
    )
  })

  it('没有额外额度时不显示这一行', async () => {
    const user = userEvent.setup()
    renderCell()

    await user.click(
      await screen.findByRole('button', { name: /5h · Remaining 62%/ })
    )
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).queryByText(/Extra credits/)).toBeNull()
  })
})

// 2026-10-22：智谱 GLM 的额度重置卡。要求三条：① 张数照厂商持仓显示（0 张也显示）；
// ② 这一块在「点条条打开的余量弹窗」里，表格单元格只留进度条；
// ③ 「用一张」是不可逆花费 ⇒ 必须先确认，取消绝不发请求。
describe('CodingPlanQuotaCell 额度重置卡', () => {
  const withResets: AccountCodingPlanQuota = {
    ...quota,
    resets: {
      five_hour: [
        {
          id: '6',
          grant_type: 'GLOBAL',
          expires_at: '2026-12-22T23:59:59+08:00',
        },
        {
          id: '7',
          grant_type: 'GLOBAL',
          expires_at: '2026-12-22T23:59:59+08:00',
        },
        {
          id: '8',
          grant_type: 'GLOBAL',
          expires_at: '2026-12-22T23:59:59+08:00',
        },
      ],
      week: [],
      last_five_hour_used_at: '2026-09-05T19:32:06+08:00',
    },
  }

  async function openDetails() {
    const user = userEvent.setup()
    renderCell()
    await user.click(
      await screen.findByRole('button', { name: /5h · Remaining 62%/ })
    )
    const dialog = await screen.findByRole('dialog')
    return { user, dialog }
  }

  beforeEach(() => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue(withResets)
  })

  it('单元格里不再显示重置卡，只留进度条', async () => {
    renderCell()

    await screen.findByRole('button', { name: /5h · Remaining 62%/ })
    expect(screen.queryByText('Reset cards')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Use one' })).toBeNull()
  })

  it('弹窗里按张列出各档持仓，0 张的档也显示', async () => {
    const { dialog } = await openDetails()

    expect(within(dialog).getByText('Reset cards')).toBeInTheDocument()
    expect(within(dialog).getAllByText('5h').length).toBeGreaterThan(0)
    expect(within(dialog).getByText('×3')).toBeInTheDocument()
    // 周档 0 张也要显示 —— 否则「本来就没有」和「接口没给」分不清
    expect(within(dialog).getAllByText('Weekly').length).toBeGreaterThan(0)
    expect(within(dialog).getByText('×0')).toBeInTheDocument()
    // 一张卡一行、一行一个「用一张」
    expect(
      within(dialog).getAllByRole('button', { name: 'Use one' })
    ).toHaveLength(3)
  })

  it('每张卡各自的到期时间都要显示，快到期的排最前并标「优先级」', async () => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue({
      ...quota,
      resets: {
        // 故意乱序给：有效期各不相同（官方持仓就是一张一条，不能合并成最近到期）
        five_hour: [
          {
            id: '9',
            grant_type: 'GLOBAL',
            expires_at: '2027-01-15T23:59:59+08:00',
          },
          {
            id: '7',
            grant_type: 'GLOBAL',
            expires_at: '2026-12-22T23:59:59+08:00',
          },
          {
            id: '8',
            grant_type: 'GLOBAL',
            expires_at: '2027-01-02T12:00:00+08:00',
          },
        ],
        week: [
          {
            id: '20',
            grant_type: 'GLOBAL',
            expires_at: '2026-12-30T23:59:59+08:00',
          },
        ],
      },
    })
    const { dialog } = await openDetails()

    const expiries = within(dialog)
      .getAllByText(/Expires /)
      .map((node) => node.textContent ?? '')
    expect(expiries).toHaveLength(4)
    // DOM 顺序 = 5h 档三行（按过期升序）→ 周档一行
    expect(expiries[0]).toContain('2026-12-22')
    expect(expiries[1]).toContain('2027-01-02')
    expect(expiries[2]).toContain('2027-01-15')
    expect(expiries[3]).toContain('2026-12-30')

    // 「优先级」标在每档最快到期那张上：两档都有卡 ⇒ 两个标记
    expect(within(dialog).getAllByText('Priority')).toHaveLength(2)
  })

  it('取消确认不会用掉卡', async () => {
    const { user, dialog } = await openDetails()

    await user.click(
      within(dialog).getAllByRole('button', { name: 'Use one' })[0]
    )
    const confirm = (await screen.findAllByRole('dialog')).at(-1)
    if (!confirm) {
      throw new Error('expected a confirmation dialog')
    }
    expect(within(confirm).getByText('Use a reset card?')).toBeInTheDocument()

    await user.click(within(confirm).getByRole('button', { name: 'Cancel' }))
    expect(resetAccountCodingPlanCard).not.toHaveBeenCalled()
  })

  it('确认后按最早一张卡的 id 提交', async () => {
    vi.mocked(resetAccountCodingPlanCard).mockResolvedValue({
      five_hour: [],
      week: [],
    })
    const { user, dialog } = await openDetails()

    await user.click(
      within(dialog).getAllByRole('button', { name: 'Use one' })[0]
    )
    const confirm = (await screen.findAllByRole('dialog')).at(-1)
    if (!confirm) {
      throw new Error('expected a confirmation dialog')
    }
    await user.click(within(confirm).getByRole('button', { name: 'Use one' }))

    expect(resetAccountCodingPlanCard).toHaveBeenCalledWith(7, 'five_hour', '6')
  })

  it('卡多时默认收起（≤3 张才默认展开），点档头可展开/收起', async () => {
    const user = userEvent.setup()
    const cards = Array.from({ length: 5 }, (_, i) => ({
      id: String(30 + i),
      grant_type: 'GLOBAL',
      expires_at: `2026-12-${String(10 + i).padStart(2, '0')}T23:59:59+08:00`,
    }))
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue({
      ...quota,
      resets: { five_hour: cards, week: [] },
    })

    renderCell()
    await user.click(
      await screen.findByRole('button', { name: /5h · Remaining 62%/ })
    )
    const dialog = await screen.findByRole('dialog')

    const header = within(dialog).getByRole('button', { name: /5h/ })
    // 5 张 ⇒ 默认收起：档头仍显示「最早到期」，但一行卡都不渲染
    expect(header).toHaveAttribute('aria-expanded', 'false')
    expect(
      within(dialog).queryAllByRole('button', { name: 'Use one' })
    ).toHaveLength(0)
    expect(within(dialog).getByText(/Expires 2026-12-10/)).toBeInTheDocument()

    await user.click(header)
    expect(within(dialog).getByRole('button', { name: /5h/ })).toHaveAttribute(
      'aria-expanded',
      'true'
    )
    expect(
      within(dialog).getAllByRole('button', { name: 'Use one' })
    ).toHaveLength(5)

    // 再点一次收回去
    await user.click(within(dialog).getByRole('button', { name: /5h/ }))
    expect(
      within(dialog).queryAllByRole('button', { name: 'Use one' })
    ).toHaveLength(0)
  })

  it('厂商没有重置卡概念时打开弹窗也没有这一块', async () => {
    vi.mocked(getAccountCodingPlanQuota).mockResolvedValue(quota)
    const { dialog } = await openDetails()

    expect(within(dialog).queryByText('Reset cards')).toBeNull()
  })
})
