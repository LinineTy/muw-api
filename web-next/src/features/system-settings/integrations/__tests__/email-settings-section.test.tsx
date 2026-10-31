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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState, type ComponentProps } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { createEmailSchema } from '../email-settings-schema'
import { EmailSettingsSection } from '../email-settings-section'

type EmailValues = ComponentProps<typeof EmailSettingsSection>['defaultValues']

const resendAndSmtp = JSON.stringify([
  {
    id: 'resend-1',
    name: 'Resend 主',
    type: 'resend',
    active: true,
    from: 'notify@example.com',
    api_key_configured: true,
  },
  {
    id: 'smtp-1',
    name: '自建 SMTP',
    type: 'smtp',
    active: false,
    server: 'smtp.example.com',
    port: 587,
    account: 'sender@example.com',
    from: 'sender@example.com',
    start_tls_enabled: true,
    token_configured: true,
  },
])

const defaults: EmailValues = { EmailProviders: resendAndSmtp }

function EmailFixture(props: { values: EmailValues }) {
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  return (
    <SettingsPageProvider actionsContainer={actions}>
      <div ref={setActions} />
      <EmailSettingsSection defaultValues={props.values} />
    </SettingsPageProvider>
  )
}

function renderEmail(values: Partial<EmailValues> = {}) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EmailFixture values={{ ...defaults, ...values }} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

afterEach(() => vi.restoreAllMocks())

describe('email delivery settings', () => {
  it('lists every provider with its state', () => {
    renderEmail()
    expect(screen.getByRole('radio', { name: 'Resend 主' })).toBeChecked()
    expect(screen.getByRole('radio', { name: '自建 SMTP' })).not.toBeChecked()
    expect(screen.getAllByText('Configured')).toHaveLength(2)
    expect(screen.getByText('Used for delivery')).toBeVisible()
    expect(
      screen.getByText('smtp.example.com · sender@example.com')
    ).toBeVisible()
  })

  it('switches the active provider in one option write', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail()

    await user.click(screen.getByRole('radio', { name: '自建 SMTP' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    expect(payload.key).toBe('EmailProviders')
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    expect(entries[0]).toMatchObject({ id: 'resend-1', active: false })
    expect(entries[0]).not.toHaveProperty('api_key')
    expect(entries[1]).toMatchObject({
      id: 'smtp-1',
      active: true,
      server: 'smtp.example.com',
      port: 587,
      account: 'sender@example.com',
    })
    // 留空提交不带 token，服务端保留原值
    expect(entries[1]).not.toHaveProperty('token')
  })

  it('adds a second SMTP provider with its own credentials', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail()

    await user.click(screen.getByRole('button', { name: 'Add provider' }))
    await user.click(await screen.findByRole('menuitem', { name: 'SMTP' }))
    const name = screen.getByLabelText('Name')
    await user.clear(name)
    await user.type(name, '备用 SMTP')
    await user.type(screen.getByLabelText('SMTP Host'), 'smtp2.example.com')
    await user.type(screen.getByLabelText('Username'), 'backup@example.com')
    await user.type(screen.getByLabelText('Password / Access Token'), 'pw')
    await user.click(screen.getByRole('button', { name: 'Done' }))

    await user.click(screen.getByRole('radio', { name: '备用 SMTP' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    const added = entries.find((entry) => entry.name === '备用 SMTP')
    expect(added).toMatchObject({
      type: 'smtp',
      active: true,
      server: 'smtp2.example.com',
      account: 'backup@example.com',
      token: 'pw',
    })
    expect(entries.filter((entry) => entry.type === 'smtp')).toHaveLength(2)
  })

  it('keeps the stored SMTP token when the field stays blank', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail()

    await user.click(screen.getAllByRole('button', { name: 'Edit' })[1])
    const server = screen.getByLabelText('SMTP Host')
    await user.clear(server)
    await user.type(server, 'smtp.changed.example')
    await user.click(screen.getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    expect(entries[1]).toMatchObject({ server: 'smtp.changed.example' })
    expect(entries[1]).not.toHaveProperty('token')
  })

  it('offers one add button and shows an empty state when nothing is configured', () => {
    renderEmail({ EmailProviders: '' })
    expect(screen.getByText('No email provider yet')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Add provider' })).toBeEnabled()
    // 两个入口合成一个：不再有单独的 Add SMTP / Add Resend 按钮
    expect(screen.queryByRole('button', { name: 'Add SMTP' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Add Resend' })).toBeNull()
  })

  it('keeps the save button disabled until something changes', async () => {
    const user = renderEmail()
    expect(screen.getByRole('button', { name: 'Save Changes' })).toBeDisabled()

    await user.click(screen.getByRole('radio', { name: '自建 SMTP' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Save Changes' })).toBeEnabled()
    )
  })

  it('puts the first added provider to work instead of leaving none active', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail({ EmailProviders: '' })

    await user.click(screen.getByRole('button', { name: 'Add provider' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Resend' }))
    await user.type(
      screen.getByLabelText('Sender email address'),
      'a@example.com'
    )
    await user.type(screen.getByLabelText('Resend API key'), 're_new')
    await user.click(screen.getByRole('button', { name: 'Done' }))

    // 只有一条通道且没有别的在用 ⇒ 它自动成为在用
    expect(screen.getByRole('radio', { name: 'Resend' })).toBeChecked()

    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    expect(entries[0]).toMatchObject({ type: 'resend', active: true })
  })

  it('rejects two active providers and incomplete entries on the form boundary', () => {
    const schema = createEmailSchema((key) => key)
    const base = {
      id: 'a',
      name: 'A',
      type: 'smtp' as const,
      active: true,
      apiKey: '',
      apiKeyConfigured: false,
      token: '',
      tokenConfigured: false,
      server: 'smtp.example.com',
      port: '587',
      account: 'a@example.com',
      sslEnabled: false,
      startTlsEnabled: true,
      insecureSkipVerify: false,
      forceAuthLogin: false,
      from: '',
    }

    expect(
      schema.safeParse({
        EmailProviders: [base, { ...base, id: 'b', type: 'resend' as const }],
      }).success
    ).toBe(false)

    expect(
      schema.safeParse({
        EmailProviders: [{ ...base, server: '', account: '' }],
      }).success
    ).toBe(false)

    expect(
      schema.safeParse({
        EmailProviders: [
          {
            ...base,
            type: 'resend' as const,
            active: true,
            from: 'nobody',
            apiKey: 're_1',
          },
        ],
      }).success
    ).toBe(false)

    expect(schema.safeParse({ EmailProviders: [base] }).success).toBe(true)
  })
})
