// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { NotificationSection } from '../notification-section'

const catalog = {
  success: true,
  message: '',
  data: {
    email_configured: false,
    email_provider: 'smtp',
    channels: [
      {
        key: 'web',
        locked: true,
        enabled: true,
        stats: { enabled: 12, configured: 12 },
      },
      {
        key: 'email',
        locked: false,
        enabled: false,
        stats: { enabled: 7, configured: 2 },
      },
      {
        key: 'webhook',
        locked: false,
        enabled: true,
        stats: { enabled: 1, configured: 1 },
      },
      {
        key: 'bark',
        locked: false,
        enabled: true,
        stats: { enabled: 0, configured: 0 },
      },
      {
        key: 'gotify',
        locked: false,
        enabled: true,
        stats: { enabled: 0, configured: 0 },
      },
    ],
    matrix_stats: {
      quota_exceed: { web: 12, email: 7 },
      mail_verification: { email: 7 },
    },
    email_shell: { enabled: false },
    types: [
      {
        type: 'quota_exceed',
        audience: 'user',
        title: '余额不足提醒',
        trigger: '余额在这一次扣费中跨过阈值时提醒一次。',
        recipients: '用户本人',
        channels: ['站内消息', '邮件'],
        mail: true,
        rate_limit: '每个窗口最多 2 条',
        editable: true,
        vars: [{ name: 'quota', label: '剩余额度', sample: '$1.00' }],
        sample: { quota: '$1.00' },
        override: {},
        default_subject: '额度不足提醒',
        default_body: '剩余额度 {{quota}}',
        stats: { total: 3, unread: 1, last_at: 1793297875 },
      },
      {
        type: 'mail_verification',
        audience: 'user',
        title: '邮箱验证码',
        trigger: '用户请求验证码时立即发送。',
        recipients: '用户填写的邮箱',
        channels: ['邮件'],
        rate_limit: '受频控中间件限制',
        editable: false,
        vars: [],
        sample: {},
        override: {},
        default_subject: '验证码',
        default_body: '你的验证码是 123456',
        stats: { total: 0, unread: 0, last_at: 0 },
      },
    ],
  },
}

function renderSection() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <NotificationSection />
    </QueryClientProvider>
  )
}

describe('NotificationSection', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
  })

  it('lists every notification type with its delivery facts', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    renderSection()

    expect(await screen.findByText('余额不足提醒')).toBeInTheDocument()
    expect(screen.getByText('邮箱验证码')).toBeInTheDocument()
    expect(screen.getByText('用户本人')).toBeInTheDocument()
    // 没发过的类型要显式写出来，而不是留空
    expect(screen.getByText('Never sent')).toBeInTheDocument()
    // 邮件通道没配好时必须提示，避免「模板改了但发不出去」
    expect(
      screen.getByText(
        'The email channel is not configured yet, so mail notifications cannot be delivered.'
      )
    ).toBeInTheDocument()
  })

  it('saves a custom subject through the template endpoint', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } } as never)
    renderSection()

    await userEvent.click(await screen.findByText('余额不足提醒'))
    const subject = await screen.findByLabelText('Subject')
    await userEvent.clear(subject)
    await userEvent.type(subject, '快没钱了')
    await userEvent.click(screen.getByTestId('notify-template-save'))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/notifications', {
        type: 'quota_exceed',
        disabled: false,
        subject: '快没钱了',
        body: '',
        // 没改过通道 = 保持这类通知当前可用的全部通道
        channels: ['web', 'email', 'webhook', 'bark', 'gotify'],
      })
    )
  })

  it('lets an admin drop one channel for a single type', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } } as never)
    renderSection()

    await userEvent.click(await screen.findByText('余额不足提醒'))
    await screen.findByLabelText('Subject')
    // 「这类通知发往」里取消邮件，只留站内
    await userEvent.click(screen.getByRole('checkbox', { name: 'Email' }))
    await userEvent.click(screen.getByTestId('notify-template-save'))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/notifications', {
        type: 'quota_exceed',
        disabled: false,
        subject: '',
        body: '',
        channels: ['web', 'webhook', 'bark', 'gotify'],
      })
    )
  })

  it('treats an empty channel selection as turning the type off', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } } as never)
    renderSection()

    await userEvent.click(await screen.findByText('余额不足提醒'))
    await screen.findByLabelText('Subject')
    for (const label of ['In-app', 'Email', 'Webhook', 'Bark', 'Gotify']) {
      await userEvent.click(screen.getByRole('checkbox', { name: label }))
    }
    await userEvent.click(screen.getByTestId('notify-template-save'))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/notifications', {
        type: 'quota_exceed',
        disabled: true,
        subject: '',
        body: '',
        channels: [],
      })
    )
  })

  it('sends every channel state when one channel is switched', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } } as never)
    renderSection()

    // 关掉站内这条通道时必须一并带上邮件的「关」状态：
    // 后端只持久化 false 项，单键提交会把已经关掉的邮件重新放回来
    const switches = await screen.findAllByRole('switch')
    await userEvent.click(switches[0])

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/notification_channels', {
        channels: {
          web: false,
          email: false,
          webhook: true,
          bark: true,
          gotify: true,
        },
      })
    )
  })

  it('wraps a mail-capable preview in the site shell', async () => {
    const withShell = structuredClone(catalog)
    Object.assign(withShell.data.email_shell, {
      enabled: true,
      accent: '#c8452f',
      header: 'Muw API',
      footer: '页脚文案',
    })
    vi.spyOn(api, 'get').mockResolvedValue({ data: withShell } as never)
    renderSection()

    await userEvent.click(await screen.findByText('余额不足提醒'))
    const frame = await screen.findByTitle('notify-preview')
    const doc = frame.getAttribute('srcdoc') ?? ''
    // 预置的外壳必须出现在预览里，否则「看到的样子」和「收到的样子」不一致
    expect(doc).toContain('Muw API')
    expect(doc).toContain('页脚文案')
    expect(doc).toContain('#c8452f')
  })

  it('leaves the preview unwrapped when the shell is off', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    renderSection()

    await userEvent.click(await screen.findByText('余额不足提醒'))
    const frame = await screen.findByTitle('notify-preview')
    const doc = frame.getAttribute('srcdoc') ?? ''
    expect(doc).not.toContain('border-radius:14px')
  })
  it('keeps system templates read-only', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: catalog } as never)
    renderSection()

    await userEvent.click(await screen.findByText('邮箱验证码'))
    expect(
      await screen.findByText(
        'This template is generated by the system and cannot be edited.'
      )
    ).toBeInTheDocument()
    expect(screen.getByTestId('notify-template-save')).toBeDisabled()
  })
})
