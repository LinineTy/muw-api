// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, it } from 'vitest'

import en from '@/i18n/locales/en.json'

import type { RateLimit } from '../api'
import { RateLimits } from '../rate-limits'
import type { ApiResult, ModelGroup } from '../types'

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: en.translation } },
})

const groups = [
  { id: 1, name: 'default', display_name: 'Default', enabled: true },
  { id: 2, name: 'vip', display_name: 'VIP', enabled: true },
] as unknown as ModelGroup[]

const limit: RateLimit = {
  id: 9,
  scope: 'channel_model',
  model_group_id: 0,
  group_name: '',
  channel_id: 3,
  channel_name: 'openai-a',
  account_id: 0,
  model_name: 'gpt-4o',
  user_id: 0,
  user_name: '',
  rpm: 60,
  qps: 2,
  window_seconds: 0,
  window_total: 0,
  window_success: 0,
  concurrency: 0,
  enabled: true,
}

function renderBlock(
  rows: RateLimit[] = [],
  mountedModels: string[] = ['gpt-4o']
) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  })
  queryClient.setQueryData(['model-groups', 'rate-limits'], {
    success: true,
    data: rows,
  } as ApiResult<RateLimit[]>)
  queryClient.setQueryData(
    ['model-groups', 'channel-options'],
    [{ id: 3, name: 'openai-a', models: ['gpt-4o', 'gpt-4o-mini'] }]
  )
  return render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <RateLimits
          groups={groups}
          userGroups={['default', 'vip']}
          models={mountedModels}
        />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

async function openGroup(
  user: ReturnType<typeof userEvent.setup>,
  label: string
) {
  await user.click(screen.getByRole('button', { name: new RegExp(label) }))
  return screen.getByRole('dialog')
}

function rowAt(dialog: HTMLElement, index = 0) {
  const rows = dialog.querySelectorAll('[data-slot="limit-row"]')
  return within(rows[index] as HTMLElement)
}

function lastDialog() {
  const dialogs = screen.getAllByRole('dialog')
  return dialogs[dialogs.length - 1]
}

describe('RateLimits', () => {
  it('概览：外层按组给卡，带条数与限速区间', () => {
    renderBlock([limit])

    expect(screen.getByRole('button', { name: /Shared/ })).toBeVisible()
    expect(screen.getByRole('button', { name: /Per user/ })).toBeVisible()
    expect(screen.getByRole('button', { name: /Named users/ })).toBeVisible()
    expect(screen.getByText('1 limits')).toBeVisible()
    expect(
      screen.getByText('Rate limits 60 ~ 60 RPM · 2 ~ 2 QPS')
    ).toBeVisible()
  })

  it('组里没配的组用 - 占位', () => {
    renderBlock([limit])

    const perUser = screen.getByRole('button', { name: /Per user/ })
    expect(within(perUser).getAllByText('-')).toHaveLength(2)
  })

  it('分组弹窗：列类型 / 对象 / 数值', async () => {
    const user = userEvent.setup()
    renderBlock([limit])

    const dialog = await openGroup(user, 'Shared')

    expect(rowAt(dialog).getByText('Channel × model')).toBeVisible()
    expect(rowAt(dialog).getByText('#3 openai-a × gpt-4o')).toBeVisible()
    expect(rowAt(dialog).getByText('60 RPM · 2 QPS')).toBeVisible()
    expect(rowAt(dialog).getByText('Active')).toBeVisible()
  })

  it('空组给空态，新建从弹窗进（并给出这一层的说明）', async () => {
    const user = userEvent.setup()
    renderBlock()

    const dialog = await openGroup(user, 'Shared')
    expect(
      within(dialog).getByText('No limits configured in this group yet.')
    ).toBeVisible()

    await user.click(within(dialog).getByRole('button', { name: 'New limit' }))

    const editor = lastDialog()
    expect(
      within(editor).getByText(
        'All channels of this model share one bucket, to protect upstreams'
      )
    ).toBeVisible()
  })

  // 「模型」这一层本来就不带渠道：不选渠道也得能选模型（取全站渠道的并集），
  // 之前只接渠道/组挂载，列表是空的、模型根本选不出来
  it('没选渠道的层次也能选模型', async () => {
    const user = userEvent.setup()
    renderBlock()

    const dialog = await openGroup(user, 'Shared')
    await user.click(within(dialog).getByRole('button', { name: 'New limit' }))

    const editor = lastDialog()
    const searchable = within(editor).getAllByPlaceholderText('Search')
    await user.click(searchable[0])

    expect(await screen.findByText('gpt-4o-mini')).toBeVisible()
  })

  it('已有的限速能点开改（回填原值）', async () => {
    const user = userEvent.setup()
    renderBlock([limit])

    const dialog = await openGroup(user, 'Shared')
    await user.click(within(dialog).getByRole('button', { name: 'Edit' }))

    const editor = lastDialog()
    expect(within(editor).getByDisplayValue('60')).toBeVisible()
    expect(
      within(editor).getByText(
        'That channel serving that model shares one bucket, to protect upstreams'
      )
    ).toBeVisible()
  })

  it('选了渠道之后，模型下拉里出的是该渠道的模型', async () => {
    const user = userEvent.setup()
    renderBlock([limit])

    const dialog = await openGroup(user, 'Shared')
    await user.click(within(dialog).getByRole('button', { name: 'Edit' }))

    const editor = lastDialog()
    const searchable = within(editor).getAllByPlaceholderText('Search')
    await user.click(searchable[0])

    expect(await screen.findByText('gpt-4o-mini')).toBeVisible()
  })

  it('渠道层：目标只列渠道（不带模型）', async () => {
    const user = userEvent.setup()
    renderBlock([
      { ...limit, id: 10, scope: 'channel', model_name: '', channel_id: 3 },
    ])

    const dialog = await openGroup(user, 'Shared')
    expect(rowAt(dialog).getByText('Channel')).toBeVisible()
    expect(rowAt(dialog).getByText('#3 openai-a')).toBeVisible()
  })

  it('用户 × 渠道 × 模型：目标把用户 / 渠道 / 模型都列出来', async () => {
    const user = userEvent.setup()
    renderBlock([
      {
        ...limit,
        id: 11,
        scope: 'user_channel_model',
        user_id: 7,
        user_name: 'alice',
      },
    ])

    const dialog = await openGroup(user, 'Named users')
    expect(rowAt(dialog).getByText('User × channel × model')).toBeVisible()
    expect(
      rowAt(dialog).getByText('#7 alice × #3 openai-a × gpt-4o')
    ).toBeVisible()
  })

  it('并发上限也算配了指标：只配并发就不是空档，限制值显示 N concurrent', async () => {
    const user = userEvent.setup()
    renderBlock([{ ...limit, id: 13, rpm: 0, qps: 0, concurrency: 3 }])

    const dialog = await openGroup(user, 'Shared')
    expect(rowAt(dialog).getByText('3 concurrent')).toBeVisible()
    expect(rowAt(dialog).getByText('Active')).toBeVisible()
  })

  it('空档（数值全 0）标成未配置', async () => {
    const user = userEvent.setup()
    renderBlock([{ ...limit, id: 12, rpm: 0, qps: 0 }])

    const dialog = await openGroup(user, 'Shared')
    expect(rowAt(dialog).getByText('Not configured ⚠')).toBeVisible()
  })

  it('编辑弹窗的层次下拉里列全了维度', async () => {
    const user = userEvent.setup()
    renderBlock()

    const dialog = await openGroup(user, 'Shared')
    await user.click(within(dialog).getByRole('button', { name: 'New limit' }))
    const editor = lastDialog()
    await user.click(within(editor).getAllByRole('combobox')[0])

    for (const label of [
      'Channel (shared bucket)',
      'Channel × model group (shared bucket)',
      'User × model',
      'User × channel',
    ]) {
      expect(await screen.findByRole('option', { name: label })).toBeVisible()
    }
  })
})

// 限速查询的模型下拉读"全站模型"（所有渠道模型的并集），不读当前选中模型组的挂载
// 清单 —— 否则不选模型组时列表是空的，模型根本选不出来。
it('限速查询的模型下拉没选模型组也有东西可选', async () => {
  const user = userEvent.setup()
  renderBlock([], [])

  await user.click(screen.getByRole('button', { name: 'Rate limit query' }))
  const dialog = lastDialog()
  await user.click(within(dialog).getByPlaceholderText('Search'))

  expect(
    await screen.findByRole('option', { name: 'gpt-4o-mini' })
  ).toBeVisible()
  expect(screen.getByRole('option', { name: 'gpt-4o' })).toBeVisible()
})

// 查询弹窗的模型候选跟着渠道走：选了渠道只列该渠道的模型，渠道清单为空时退回全站。
it('modelOptionsForChannel 按渠道收窄模型候选', async () => {
  const { modelOptionsForChannel } = await import('../rate-limit-meta')
  const channels = [
    { id: 3, name: 'openai-a', models: ['gpt-4o', 'gpt-4o-mini'] },
    { id: 4, name: 'openai-b', models: [] },
  ]
  const all = ['claude-x', 'gpt-4o', 'gpt-4o-mini']

  expect(modelOptionsForChannel(all, channels, 0)).toEqual(all)
  expect(modelOptionsForChannel(all, channels, 3)).toEqual([
    'gpt-4o',
    'gpt-4o-mini',
  ])
  expect(modelOptionsForChannel(all, channels, 4)).toEqual(all)
  expect(modelOptionsForChannel(all, channels, 99)).toEqual(all)
})
