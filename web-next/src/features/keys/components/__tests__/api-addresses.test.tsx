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
import {
  cleanup,
  render,
  screen,
  within,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY, type StatusData } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

import { ApiKeysPrimaryButtons } from '../api-keys-primary-buttons'
import { ApiKeysProvider } from '../api-keys-provider'

// 专属地址的协议跟随页面：jsdom 跑在 http://localhost 下。
const SCHEME = window.location.protocol === 'http:' ? 'http' : 'https'

let client: QueryClient

function signIn(options: {
  api_label?: string
  api_domains?: string[]
  api_domain?: string
}) {
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'tester',
    role: 1,
    activated: true,
    ...options,
  })
}

beforeEach(() => {
  localStorage.clear()
  client = new QueryClient({
    defaultOptions: { queries: { enabled: false, retry: false } },
  })
})

afterEach(() => {
  cleanup()
  client.clear()
  localStorage.clear()
  useAuthStore.getState().auth.setUser(null)
})

function renderAddresses(status: StatusData) {
  client.setQueryData(STATUS_QUERY_KEY, status)
  return render(
    <QueryClientProvider client={client}>
      <ApiKeysProvider>
        {/* 我方：批量操作开关为必填 props */}
        <ApiKeysPrimaryButtons batchMode={false} onBatchModeChange={() => {}} />
      </ApiKeysProvider>
    </QueryClientProvider>
  )
}

it("lists the account's dedicated addresses and copies the chosen one", async () => {
  const user = userEvent.setup()
  const writeText = vi.spyOn(navigator.clipboard, 'writeText')
  signIn({
    api_label: 'abc12345',
    api_domains: ['api.example.com', 'eu.api.example.com'],
  })
  renderAddresses({
    server_address: 'https://console.example.com',
    api_domains: ['api.example.com', 'eu.api.example.com'],
    api_domain_enforce: true,
  })

  await user.click(screen.getByRole('button', { name: 'API Addresses' }))
  const dialog = await screen.findByRole('dialog', { name: 'API Addresses' })
  const rows = within(dialog).getAllByRole('listitem')
  expect(rows).toHaveLength(2)
  expect(rows[0]).toHaveTextContent('Your API address')
  expect(
    within(rows[0]).getByText(`${SCHEME}://abc12345.api.example.com`)
  ).toBeVisible()
  expect(rows[1]).toHaveTextContent('Backup API address')
  expect(
    within(rows[1]).getByText(`${SCHEME}://abc12345.eu.api.example.com`)
  ).toBeVisible()
  // 面板域不再作为 API 地址出现
  expect(within(dialog).queryByText('https://console.example.com')).toBeNull()

  await user.click(
    within(rows[1]).getByRole('button', {
      name: `Copy API URL: ${SCHEME}://abc12345.eu.api.example.com`,
    })
  )
  expect(writeText).toHaveBeenCalledWith(
    `${SCHEME}://abc12345.eu.api.example.com`
  )
})

it.each([
  {
    status: {
      server_address: 'https://gateway.example.com/proxy/',
    },
    label: 'Default API address',
    url: 'https://gateway.example.com/proxy',
  },
  {
    status: {},
    label: 'Current domain',
    url: window.location.origin,
  },
])(
  'falls back to $label when dedicated domains are not configured',
  async ({ status, label, url }) => {
    const user = userEvent.setup()
    const writeText = vi.spyOn(navigator.clipboard, 'writeText')
    renderAddresses(status)

    await user.click(screen.getByRole('button', { name: 'API Addresses' }))
    const dialog = await screen.findByRole('dialog', { name: 'API Addresses' })
    expect(within(dialog).getAllByRole('listitem')).toHaveLength(1)
    expect(within(dialog).getByText(label)).toBeVisible()
    expect(within(dialog).getByText(url)).toBeVisible()
    const copy = within(dialog).getByRole('button', {
      name: `Copy API URL: ${url}`,
    })
    await waitFor(() => expect(copy).toHaveFocus())
    await user.keyboard('{Enter}')
    expect(writeText).toHaveBeenCalledWith(url)
  }
)

it('stops offering the panel domain once dedicated domains are enabled', async () => {
  const user = userEvent.setup()
  renderAddresses({
    server_address: 'https://console.example.com',
    api_domains: ['api.example.com'],
    api_domain_enforce: true,
  })

  await user.click(screen.getByRole('button', { name: 'API Addresses' }))
  const dialog = await screen.findByRole('dialog', { name: 'API Addresses' })
  expect(within(dialog).queryByText('https://console.example.com')).toBeNull()
  expect(within(dialog).queryAllByRole('listitem')).toHaveLength(0)
  expect(
    within(dialog).getByText(
      'Your account has no dedicated API address yet. Contact the administrator.'
    )
  ).toBeVisible()
})

it('lists the shared API domain while it still accepts calls', async () => {
  const user = userEvent.setup()
  renderAddresses({
    server_address: 'https://console.example.com',
    api_domains: ['api.example.com'],
    api_domain_enforce: false,
  })

  await user.click(screen.getByRole('button', { name: 'API Addresses' }))
  const dialog = await screen.findByRole('dialog', { name: 'API Addresses' })
  const rows = within(dialog).getAllByRole('listitem')
  expect(rows).toHaveLength(1)
  expect(rows[0]).toHaveTextContent('Public API address')
  expect(within(rows[0]).getByText(`${SCHEME}://api.example.com`)).toBeVisible()
  // 面板域即便未开强制也调不了模型：配置母域后它就无条件 403。
  expect(within(dialog).queryByText('https://console.example.com')).toBeNull()
})

it('keeps long addresses readable within the scrollable panel', async () => {
  const user = userEvent.setup()
  const url = `${SCHEME}://abc12345.regional-api-gateway.example.com/organization/production/openai-compatible`
  signIn({
    api_label: 'abc12345',
    api_domains: [
      'regional-api-gateway.example.com/organization/production/openai-compatible',
    ],
  })
  renderAddresses({ api_domains: ['regional-api-gateway.example.com'] })

  await user.click(screen.getByRole('button', { name: 'API Addresses' }))
  const dialog = await screen.findByRole('dialog', { name: 'API Addresses' })
  expect(dialog).toHaveClass('max-w-[calc(100vw-2rem)]', 'overflow-y-auto')
  expect(within(dialog).getByText(url)).toHaveClass('break-all')
  expect(within(dialog).getByText(url)).not.toHaveClass('truncate')
})
