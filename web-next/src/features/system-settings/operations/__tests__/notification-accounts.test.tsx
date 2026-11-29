// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { NotifyAccountsDialog } from '../notification-accounts'

const accounts = {
  total: 2,
  items: [
    {
      id: 1,
      username: 'alice',
      display_name: '',
      activated: true,
      role: 1,
      channels: {
        email: { configured: true, detail: 'a***@example.com' },
        webhook: { configured: false, detail: '' },
        bark: { configured: false, detail: '' },
        gotify: { configured: false, detail: '' },
      },
    },
    {
      id: 2,
      username: 'bob',
      display_name: '',
      activated: false,
      role: 1,
      channels: {
        email: { configured: false, detail: '' },
        webhook: { configured: false, detail: '' },
        bark: { configured: false, detail: '' },
        gotify: { configured: false, detail: '' },
      },
    },
  ],
  summary: {
    total: 2,
    activated: 1,
    unactivated: 1,
    email_ready: 1,
    email_missing: 1,
    any_ready: 1,
    none_ready: 1,
  },
}

function renderDialog() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <NotifyAccountsDialog open onOpenChange={() => {}} />
    </QueryClientProvider>
  )
}

describe('NotifyAccountsDialog', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { data: accounts },
    } as never)
  })

  it('lists users with their channel state and keeps sending disabled until a selection', async () => {
    renderDialog()

    expect(await screen.findByText('alice')).toBeInTheDocument()
    expect(screen.getByText('bob')).toBeInTheDocument()
    expect(screen.getByText('a***@example.com')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send notice' })).toBeDisabled()
  })

  it('sends only after the second confirmation and shows skipped users with the reason', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        data: {
          requested: 1,
          delivered: 0,
          web: 0,
          email: 0,
          skipped_total: 1,
          skipped: [{ user_id: 1, username: 'alice', reason: 'unactivated' }],
        },
      },
    } as never)
    renderDialog()

    const row = (await screen.findByText('alice')).closest('tr')
    expect(row).not.toBeNull()
    await userEvent.click(within(row as HTMLElement).getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: 'Send notice' }))

    const dialogs = await screen.findAllByRole('dialog')
    const compose = dialogs[dialogs.length - 1]
    const [titleInput, bodyInput] = within(compose).getAllByRole('textbox')
    await userEvent.type(titleInput, 'Maintenance')
    await userEvent.type(bodyInput, 'Tonight 23:00')

    await userEvent.click(
      within(compose).getByRole('button', { name: 'Send notice' })
    )
    expect(post).not.toHaveBeenCalled()

    await userEvent.click(
      within(compose).getByRole('button', { name: 'Confirm send' })
    )

    expect(
      await within(compose).findByText('Delivered 0, skipped 1')
    ).toBeInTheDocument()
    expect(within(compose).getByText('alice')).toBeInTheDocument()
    expect(within(compose).getByText('Unactivated')).toBeInTheDocument()
    expect(post).toHaveBeenCalledWith(
      '/api/option/notification_deliver',
      expect.objectContaining({
        user_ids: [1],
        title: 'Maintenance',
        body: 'Tonight 23:00',
      })
    )
  })
})
