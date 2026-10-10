// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, it } from 'vitest'

import { RateLimits } from '../rate-limits'
import type { RateLimit } from '../api'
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

function renderBlock(rows: RateLimit[] = []) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  })
  queryClient.setQueryData(['model-groups', 'rate-limits'], {
    success: true,
    data: rows,
  } as ApiResult<RateLimit[]>)
  queryClient.setQueryData(['model-groups', 'channel-options'], [
    { id: 3, name: 'openai-a', models: ['gpt-4o', 'gpt-4o-mini'] },
  ])
  return render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <RateLimits groups={groups} userGroups={['default', 'vip']} />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

describe('RateLimits 的目标选择', () => {
  it('触发按钮显示可读文案，不显示原始值', async () => {
    const user = userEvent.setup()
    renderBlock()

    await user.click(screen.getByRole('button', { name: 'New' }))

    const triggers = screen.getAllByRole('combobox')
    expect(triggers).toHaveLength(2)
    // 作用域显示文案，而不是 scope 的原始值
    expect(triggers[0]).toHaveTextContent('Model group')
    expect(screen.queryByText('model_group')).toBeNull()
    // 模型组显示组名，而不是 id
    expect(triggers[1]).toHaveTextContent('default')
  })

  it('列表里模型组的操作对象显示组名', () => {
    renderBlock([
      {
        id: 1,
        scope: 'model_group',
        model_group_id: 2,
        group_name: '',
        channel_id: 0,
        model_name: '',
        user_id: 0,
        rpm: 60,
        qps: 0,
        window_seconds: 0,
        window_total: 0,
        window_success: 0,
        enabled: true,
      },
    ])

    expect(screen.getByText('vip')).toBeVisible()
  })
})

describe('RateLimits 的维度与目标', () => {
  it('用户档：user_id=0 显示为全部用户', () => {
    renderBlock([
      {
        id: 1,
        scope: 'user',
        model_group_id: 0,
        group_name: '',
        channel_id: 0,
        model_name: '',
        user_id: 0,
        rpm: 0,
        qps: 0,
        window_seconds: 60,
        window_total: 100,
        window_success: 0,
        enabled: true,
      },
    ])

    expect(screen.getByText('All users')).toBeVisible()
    expect(screen.getByText('60seconds · Requests per window 100')).toBeVisible()
  })

  it('用户组档：目标显示组名', () => {
    renderBlock([
      {
        id: 2,
        scope: 'user_group',
        model_group_id: 0,
        group_name: 'vip',
        channel_id: 0,
        model_name: '',
        user_id: 0,
        rpm: 30,
        qps: 2,
        window_seconds: 0,
        window_total: 0,
        window_success: 0,
        enabled: true,
      },
    ])

    expect(screen.getByText('vip')).toBeVisible()
    expect(screen.getByText('RPM 30 · QPS 2')).toBeVisible()
  })
})
