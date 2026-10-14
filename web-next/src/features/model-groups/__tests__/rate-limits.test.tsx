// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, it } from 'vitest'

import type { RateLimit } from '../api'
import { RateLimits } from '../rate-limits'
import type { ApiResult, ModelGroup } from '../types'

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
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
  model_name: 'gpt-4o',
  user_id: 0,
  user_name: '',
  rpm: 60,
  qps: 2,
  window_seconds: 0,
  window_total: 0,
  window_success: 0,
  enabled: true,
}

function renderBlock(rows: RateLimit[] = []) {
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
          models={['gpt-4o']}
        />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

describe('RateLimits', () => {
  it('列表按层次卡片显示，RPM 与 QPS 各自一格', () => {
    renderBlock([limit])

    expect(screen.getByText('Channel × model (shared bucket)')).toBeVisible()
    expect(screen.getByText('#3 openai-a · gpt-4o')).toBeVisible()
    expect(screen.getByText('RPM 60')).toBeVisible()
    expect(screen.getByText('QPS 2')).toBeVisible()
  })

  it('新建走弹窗，并给出这一层的说明', async () => {
    const user = userEvent.setup()
    renderBlock()

    await user.click(screen.getByRole('button', { name: 'New' }))

    const dialog = screen.getByRole('dialog')
    expect(
      within(dialog).getByText(
        'All channels of this model share one bucket, to protect upstreams'
      )
    ).toBeVisible()
  })

  it('选了渠道之后，模型下拉里出的是该渠道的模型', async () => {
    const user = userEvent.setup()
    renderBlock([limit])

    await user.click(screen.getByRole('button', { name: 'Edit' }))

    const dialog = screen.getByRole('dialog')
    // 模型下拉排在渠道之前
    const searchable = within(dialog).getAllByPlaceholderText('Search')
    await user.click(searchable[0])

    expect(await screen.findByText('gpt-4o-mini')).toBeVisible()
  })

  it('已有的限速能点开改（不是只有开关）', async () => {
    const user = userEvent.setup()
    renderBlock([limit])

    await user.click(screen.getByRole('button', { name: 'Edit' }))

    const dialog = screen.getByRole('dialog')
    // 回填了原来的值
    expect(within(dialog).getByDisplayValue('60')).toBeVisible()
    expect(
      within(dialog).getByText(
        'That channel serving that model shares one bucket, to protect upstreams'
      )
    ).toBeVisible()
  })

  it('渠道层：目标只列渠道（不带模型）', () => {
    renderBlock([
      { ...limit, id: 10, scope: 'channel', model_name: '', channel_id: 3 },
    ])

    expect(screen.getByText('Channel (shared bucket)')).toBeVisible()
    expect(screen.getByText('#3 openai-a')).toBeVisible()
  })

  it('用户 × 渠道 × 模型：目标把用户 / 渠道 / 模型都列出来', () => {
    renderBlock([
      {
        ...limit,
        id: 11,
        scope: 'user_channel_model',
        user_id: 7,
        user_name: 'alice',
      },
    ])

    expect(screen.getByText('User × channel × model')).toBeVisible()
    expect(screen.getByText('#7 alice · #3 openai-a · gpt-4o')).toBeVisible()
  })

  it('层次下拉里列全了新增的维度', async () => {
    const user = userEvent.setup()
    renderBlock()

    await user.click(screen.getByRole('button', { name: 'New' }))
    const dialog = screen.getByRole('dialog')
    // 弹窗里第一个下拉是"层次"
    await user.click(within(dialog).getAllByRole('combobox')[0])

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
