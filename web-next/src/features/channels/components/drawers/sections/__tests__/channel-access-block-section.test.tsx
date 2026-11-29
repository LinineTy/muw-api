// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'

const listChannelBlockedUsers = vi.fn()
const addUserChannelBlock = vi.fn()
const deleteUserChannelBlock = vi.fn()
const searchUsers = vi.fn()

vi.mock('@/features/channels/api', () => ({
  listChannelBlockedUsers: (...args: unknown[]) =>
    listChannelBlockedUsers(...args),
}))
vi.mock('@/features/users/api', () => ({
  addUserChannelBlock: (...args: unknown[]) => addUserChannelBlock(...args),
  deleteUserChannelBlock: (...args: unknown[]) =>
    deleteUserChannelBlock(...args),
  searchUsers: (...args: unknown[]) => searchUsers(...args),
}))
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: en.translation } },
})

function renderSection(channelId = 12) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <I18nextProvider i18n={i18n}>
        <ChannelAccessBlockSection channelId={channelId} />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

const { ChannelAccessBlockSection } =
  await import('../channel-access-block-section')

describe('渠道侧禁用名单', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listChannelBlockedUsers.mockResolvedValue({ items: [], total: 0 })
    searchUsers.mockResolvedValue({ data: { items: [] } })
    addUserChannelBlock.mockResolvedValue(undefined)
    deleteUserChannelBlock.mockResolvedValue(undefined)
  })

  it('没有规则时给出空态，并按渠道维度取数', async () => {
    renderSection(12)
    expect(await screen.findByText('Blocked users')).toBeInTheDocument()
    expect(
      await screen.findByText('No users are blocked from this channel')
    ).toBeInTheDocument()
    expect(listChannelBlockedUsers).toHaveBeenCalledWith(12)
  })

  it('已有规则显示成可移除的徽标，点 × 调删除', async () => {
    listChannelBlockedUsers.mockResolvedValue({
      items: [
        {
          user_id: 25,
          username: 'maintainer',
          display_name: '',
          remark: '',
          created_at: 1,
        },
      ],
      total: 1,
    })
    renderSection(12)

    const badge = await screen.findByText(/#25 maintainer/)
    expect(badge).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Remove' }))
    await waitFor(() =>
      expect(deleteUserChannelBlock).toHaveBeenCalledWith(25, 12)
    )
  })

  it('搜索到的用户名点一下即加入禁用', async () => {
    listChannelBlockedUsers.mockResolvedValue({
      items: [
        {
          user_id: 25,
          username: 'maintainer',
          display_name: '',
          remark: '',
          created_at: 1,
        },
      ],
      total: 1,
    })
    searchUsers.mockResolvedValue({
      data: {
        items: [
          { id: 25, username: 'maintainer', display_name: '' },
          { id: 31, username: 'bob', display_name: '' },
        ],
      },
    })
    renderSection(12)

    await userEvent.type(
      screen.getByPlaceholderText('Search users to block'),
      'xia'
    )
    const candidate = await screen.findByRole('button', { name: /#31 · bob/ })
    await userEvent.click(candidate)
    await waitFor(() =>
      expect(addUserChannelBlock).toHaveBeenCalledWith(31, 12)
    )
  })
})
