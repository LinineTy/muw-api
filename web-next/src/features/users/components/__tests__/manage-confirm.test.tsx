import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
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
import type { Row } from '@tanstack/react-table'
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import type { User } from '../../types'
import { DataTableRowActions } from '../data-table-row-actions'
import { UsersProvider } from '../users-provider'

// 上游把用户管理的关键操作改成二验后才能做；这里把验证流程换成直接返回一次性凭据，
// 测试关注的是「确认后是否带着凭据调了接口」，不是验证弹窗本身（那有独立用例）。
vi.mock('@/features/auth/secure-verification', () => ({
  useSecureVerification: () => ({
    requestVerification: async () => ({ proof_token: 'test-proof' }),
    dialogProps: {},
  }),
  SecureVerificationDialog: () => null,
}))

const clients: QueryClient[] = []

afterEach(() => {
  for (const client of clients) client.clear()
  clients.length = 0
  cleanup()
  vi.restoreAllMocks()
})

function renderActions(user: User) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  const row = { original: user } as unknown as Row<User>
  return render(
    <QueryClientProvider client={client}>
      <UsersProvider>
        <DataTableRowActions row={row} />
      </UsersProvider>
    </QueryClientProvider>
  )
}

const regularUser: User = {
  id: 7,
  username: 'pending-user',
  display_name: 'Pending user',
  role: 1,
  status: 1,
  quota: 0,
  used_quota: 0,
  request_count: 0,
  group: 'default',
  activated: 0,
}

const adminUser: User = {
  ...regularUser,
  id: 8,
  username: 'managed-admin',
  role: 10,
  activated: 1,
}

test('promoting a user asks for confirmation before calling the API', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: null },
  })
  renderActions(regularUser)

  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  await user.click(screen.getByRole('menuitem', { name: /Promote/ }))

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Promote to Administrator',
  })
  expect(dialog).toBeVisible()
  expect(
    within(dialog).getByText(
      'Promote pending-user to administrator? Administrators can manage users, channels and system settings.'
    )
  ).toBeVisible()
  expect(post).not.toHaveBeenCalled()

  await user.click(within(dialog).getByRole('button', { name: 'Promote' }))
  await waitFor(() =>
    // 状态/角色类操作要二验：确认后必须带着一次性凭据发出去。
    expect(post).toHaveBeenCalledWith(
      '/api/user/manage',
      {
        id: 7,
        action: 'promote',
      },
      { headers: { 'X-Security-Proof': 'test-proof' } }
    )
  )
})

test('demoting an admin asks for confirmation and cancelling keeps the role', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: null },
  })
  renderActions(adminUser)

  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  await user.click(screen.getByRole('menuitem', { name: /Demote/ }))

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Demote to Regular User',
  })
  expect(dialog).toBeVisible()
  expect(post).not.toHaveBeenCalled()

  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(dialog).not.toBeVisible())
  expect(post).not.toHaveBeenCalled()
})

test('activating an account asks for confirmation first', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: null },
  })
  renderActions(regularUser)

  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  await user.click(screen.getByRole('menuitem', { name: /Activate Account/ }))

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Activate Account',
  })
  expect(dialog).toBeVisible()
  expect(post).not.toHaveBeenCalled()

  await user.click(within(dialog).getByRole('button', { name: 'Activate' }))
  await waitFor(() =>
    // 状态/角色类操作要二验：确认后必须带着一次性凭据发出去。
    expect(post).toHaveBeenCalledWith(
      '/api/user/manage',
      {
        id: 7,
        action: 'activate',
      },
      { headers: { 'X-Security-Proof': 'test-proof' } }
    )
  )
})
