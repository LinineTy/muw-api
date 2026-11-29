// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ModelGuardSection } from '../model-guard-section'

const emptyPayload = {
  success: true,
  message: '',
  data: { rules: [], status: [], models: ['GLM-5.3'] },
}

const channelsPayload = {
  success: true,
  message: '',
  data: {
    items: [
      { id: 3, name: 'openai-a', status: 1 },
      { id: 9, name: 'glm-b', status: 1 },
    ],
  },
}

const accountsPayload = {
  success: true,
  message: '',
  data: {
    items: [
      {
        account: { id: 11, name: 'GLM 套餐', coding_plan_provider: 'zhipu' },
        channel_count: 1,
        referenced: true,
      },
    ],
    total: 1,
    page: 1,
    page_size: 100,
  },
}

function renderSection() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ModelGuardSection />
    </QueryClientProvider>
  )
}

describe('ModelGuardSection', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.spyOn(api, 'get').mockImplementation((async (url: string) => {
      if (url === '/api/channel/') return { data: channelsPayload }
      if (url === '/api/account/') return { data: accountsPayload }
      return { data: emptyPayload }
    }) as never)
  })

  it('builds the rule form from project controls, not native ones', async () => {
    renderSection()
    await waitFor(() =>
      expect(api.get).toHaveBeenCalledWith('/api/option/model_guard')
    )

    await userEvent.click(
      screen.getByRole('button', { name: /New rule|新建规则/ })
    )
    const dialog = await screen.findByRole('dialog')

    // 原生 <select> 与 <input type="time"> 会拉起系统控件，破坏主题一致性
    expect(dialog.querySelector('select')).toBeNull()
    expect(dialog.querySelector('input[type="time"]')).toBeNull()
    // 对象 / 触发条件 / 起 / 止 都应是项目自己的 Select
    expect(
      dialog.querySelectorAll('[data-slot="select-trigger"]').length
    ).toBeGreaterThanOrEqual(4)
  })

  it('切换对象到渠道后，模型输入换成渠道多选', async () => {
    renderSection()
    await waitFor(() =>
      expect(api.get).toHaveBeenCalledWith('/api/option/model_guard')
    )
    await userEvent.click(
      screen.getByRole('button', { name: /New rule|新建规则/ })
    )
    const dialog = await screen.findByRole('dialog')

    // 默认是模型：有「模型」标签、没有「渠道」
    expect(screen.getByText('Models')).toBeVisible()

    await userEvent.click(
      dialog.querySelectorAll('[data-slot="select-trigger"]')[0] as HTMLElement
    )
    await userEvent.click(
      await screen.findByRole('option', { name: 'Channel' })
    )

    await waitFor(() =>
      expect(screen.getByPlaceholderText('Pick channels')).toBeVisible()
    )
  })

  it('余量规则不选账户时拦下保存', async () => {
    renderSection()
    await waitFor(() =>
      expect(api.get).toHaveBeenCalledWith('/api/option/model_guard')
    )
    const put = vi.spyOn(api, 'put').mockResolvedValue({ data: {} } as never)

    await userEvent.click(
      screen.getByRole('button', { name: /New rule|新建规则/ })
    )
    const dialog = await screen.findByRole('dialog')

    // 触发条件切到「编码套餐余量」
    await userEvent.click(
      dialog.querySelectorAll('[data-slot="select-trigger"]')[1] as HTMLElement
    )
    await userEvent.click(
      await screen.findByRole('option', { name: 'Coding plan usage' })
    )

    // 选一个模型（手填），然后直接保存
    const modelInput = screen.getByPlaceholderText('Pick models')
    await userEvent.type(modelInput, 'GLM-5.3')
    await userEvent.click(
      await screen.findByRole('option', { name: /GLM-5\.3/ })
    )

    await userEvent.click(screen.getByRole('button', { name: /Save|保存/ }))

    // 没有 Toast 容器（sonner 不在测试树里），只断言「没发请求 + 弹窗还开着」
    expect(put).not.toHaveBeenCalled()
    expect(screen.getByRole('dialog')).toBeVisible()
  })
})
