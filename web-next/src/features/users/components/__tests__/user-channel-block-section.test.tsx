// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'

const listUserChannelBlocks = vi.fn()
const addUserChannelBlocks = vi.fn()
const deleteUserChannelBlock = vi.fn()
const listChannelOptions = vi.fn()

vi.mock('@/features/users/api', () => ({
  listUserChannelBlocks: (...args: unknown[]) => listUserChannelBlocks(...args),
  addUserChannelBlocks: (...args: unknown[]) => addUserChannelBlocks(...args),
  deleteUserChannelBlock: (...args: unknown[]) =>
    deleteUserChannelBlock(...args),
}))
vi.mock('@/features/model-groups/api', () => ({
  listChannelOptions: (...args: unknown[]) => listChannelOptions(...args),
}))
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: en.translation } },
})

const { UserChannelBlockSection } =
  await import('../user-channel-block-section')

function renderSection(userId = 25) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <I18nextProvider i18n={i18n}>
        <UserChannelBlockSection userId={userId} />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

describe('用户侧渠道禁用名单', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listUserChannelBlocks.mockResolvedValue([
      { channel_id: 9016, channel_name: 'openai-a', created_at: 1762992000 },
    ])
    listChannelOptions.mockResolvedValue([
      { id: 9016, name: 'openai-a' },
      { id: 9017, name: 'openai-b' },
      { id: 9018, name: 'openai-c' },
    ])
    addUserChannelBlocks.mockResolvedValue(undefined)
    deleteUserChannelBlock.mockResolvedValue(undefined)
  })

  it('已有规则显示渠道名与禁用时间，并可按 × 放回', async () => {
    renderSection(25)
    expect(await screen.findByText(/openai-a/)).toBeInTheDocument()
    expect(screen.getByText('2025-11-13')).toBeInTheDocument()

    await userEvent.click(screen.getAllByRole('button', { name: 'Remove' })[0])
    await waitFor(() =>
      expect(deleteUserChannelBlock).toHaveBeenCalledWith(25, 9016)
    )
  })

  it('候选里不含已禁用的渠道', async () => {
    renderSection(25)
    await screen.findByText(/openai-a/)
    await userEvent.click(screen.getByRole('combobox'))
    const options = await screen.findAllByRole('option')
    const labels = options.map((option) => option.textContent ?? '')
    expect(labels.some((label) => label.includes('openai-b'))).toBe(true)
    expect(labels.some((label) => label.includes('9016'))).toBe(false)
  })
})
