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
const defaults: EmailValues = {
  QuotaRemindEnabled: true,
  QuotaRemindThreshold: '0',
  EmailProviders: JSON.stringify([
    {
      id: 'smtp-1',
      name: 'SMTP',
      type: 'smtp',
      active: true,
      from: '',
      api_key_configured: false,
    },
  ]),
  SMTPServer: 'smtp.example.com',
  SMTPPort: '587',
  SMTPAccount: 'sender@example.com',
  SMTPFrom: 'sender@example.com',
  SMTPToken: '',
  SMTPSSLEnabled: false,
  SMTPStartTLSEnabled: true,
  SMTPInsecureSkipVerify: false,
  SMTPForceAuthLogin: false,
}

const resendProviders = JSON.stringify([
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
    name: 'SMTP',
    type: 'smtp',
    active: false,
    from: '',
    api_key_configured: false,
  },
])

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
  it('lists every configured provider with its state', () => {
    renderEmail({ EmailProviders: resendProviders })
    expect(screen.getByRole('radio', { name: 'Resend 主' })).toBeChecked()
    expect(screen.getByRole('radio', { name: 'SMTP' })).not.toBeChecked()
    expect(screen.getByText('Used for delivery')).toBeVisible()
    // SMTP 那条也配好了（表单里填了 host），所以两条都显示已配置
    expect(screen.getAllByText('Configured')).toHaveLength(2)
  })

  it('sends the provider list as one option and keeps the key blank', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail({ EmailProviders: resendProviders })

    await user.click(screen.getByRole('radio', { name: 'SMTP' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    expect(payload.key).toBe('EmailProviders')
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    expect(entries).toHaveLength(2)
    expect(entries[0]).toMatchObject({
      id: 'resend-1',
      active: false,
      from: 'notify@example.com',
    })
    expect(entries[0]).not.toHaveProperty('api_key', '')
    expect(entries[1]).toMatchObject({ id: 'smtp-1', active: true })
  })

  it('adds a Resend provider and submits its key', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail()

    await user.click(screen.getByRole('button', { name: 'Add Resend' }))
    const name = screen.getByLabelText('Name')
    await user.clear(name)
    await user.type(name, '备用 Resend')
    await user.type(
      screen.getByLabelText('Sender email address'),
      'backup@example.com'
    )
    await user.type(screen.getByLabelText('Resend API key'), 're_backup')
    await user.click(screen.getByRole('button', { name: 'Done' }))

    // 新建的通道还没配好密钥前不允许选中，配好后可以切换过去
    await user.click(screen.getByRole('radio', { name: '备用 Resend' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    expect(payload.key).toBe('EmailProviders')
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    const added = entries.find((entry) => entry.name === '备用 Resend')
    expect(added).toMatchObject({
      type: 'resend',
      active: true,
      from: 'backup@example.com',
      api_key: 're_backup',
    })
    expect(entries.find((entry) => entry.type === 'smtp')).toMatchObject({
      active: false,
    })
  })

  it('keeps the stored key when the field stays blank', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail({ EmailProviders: resendProviders })

    await user.click(screen.getAllByRole('button', { name: 'Edit' })[0])
    const from = screen.getByLabelText('Sender email address')
    await user.clear(from)
    await user.type(from, 'changed@example.com')
    await user.click(screen.getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    const payload = request.mock.calls[0][1] as { key: string; value: string }
    const entries = JSON.parse(payload.value) as Array<Record<string, unknown>>
    expect(entries[0]).toMatchObject({ from: 'changed@example.com' })
    expect(entries[0]).not.toHaveProperty('api_key')
  })

  it('allows a single SMTP provider only', async () => {
    renderEmail()
    expect(screen.getByRole('button', { name: 'Add SMTP' })).toBeDisabled()
  })

  it('shows an empty state when no provider exists yet', () => {
    renderEmail({ EmailProviders: '' })
    expect(screen.getByText('No email provider yet')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Add Resend' })).toBeEnabled()
  })

  it('keeps the SMTP credentials editable for the SMTP entry', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderEmail()
    const host = screen.getByRole('textbox', { name: 'SMTP Host' })
    await user.clear(host)
    await user.type(host, 'draft.smtp.example.com')
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1))
    expect(request).toHaveBeenCalledWith('/api/option/', {
      key: 'SMTPServer',
      value: 'draft.smtp.example.com',
    })
  })

  it('rejects two active providers and invalid senders on the form boundary', () => {
    const schema = createEmailSchema((key) => key)
    const base = {
      ...defaults,
      EmailProviders: JSON.parse(resendProviders) as unknown[],
    }

    expect(
      schema.safeParse({
        ...base,
        EmailProviders: [
          {
            id: 'a',
            name: 'A',
            type: 'resend',
            active: true,
            apiKey: '',
            apiKeyConfigured: true,
            from: 'a@example.com',
          },
          {
            id: 'b',
            name: 'B',
            type: 'smtp',
            active: true,
            apiKey: '',
            apiKeyConfigured: false,
            from: '',
          },
        ],
      }).success
    ).toBe(false)

    expect(
      schema.safeParse({
        ...base,
        EmailProviders: [
          {
            id: 'a',
            name: 'A',
            type: 'resend',
            active: true,
            apiKey: 're_1',
            apiKeyConfigured: false,
            from: 'nobody',
          },
        ],
      }).success
    ).toBe(false)

    expect(
      schema.safeParse({
        ...base,
        EmailProviders: [
          {
            id: 'a',
            name: 'A\r\nBcc: other@example.com',
            type: 'resend',
            active: true,
            apiKey: 're_1',
            apiKeyConfigured: false,
            from: 'a@example.com',
          },
        ],
      }).success
    ).toBe(false)
  })
})
