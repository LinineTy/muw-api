// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { normalizeUserSettings } from '../../../lib/user-settings'
import { NotificationMatrix } from '../notification-matrix'

const catalog = {
  success: true,
  message: '',
  data: {
    types: [
      {
        type: 'quota_exceed',
        title: 'Balance running low',
        audience: 'user',
        trigger: 'Fires once when a charge crosses the threshold.',
        recipients: 'The user',
        editable: false,
        channels: ['web'],
      },
    ],
    channels: [
      {
        key: 'web',
        enabled: true,
        configured: true,
        site_enabled: true,
        detail: '',
      },
      {
        key: 'email',
        enabled: true,
        configured: true,
        site_enabled: true,
        detail: '',
      },
    ],
    notify_types: ['web', 'email'],
    matrix: {},
  },
}

const renderMatrix = () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <NotificationMatrix
        settings={normalizeUserSettings('{}')}
        onFieldChange={() => {}}
      />
    </QueryClientProvider>
  )
}

describe('NotificationMatrix', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
  })

  // 后端用户侧路由是 /api/user/notify：写成 /api/user/self/notify 会命中管理员
  // 路由的 :id（「self」），root 拿到错误体、data 为 undefined。
  it('reads the self catalog from the user route', async () => {
    const get = vi
      .spyOn(api, 'get')
      .mockResolvedValue({ data: catalog } as never)

    renderMatrix()

    await waitFor(() => expect(get).toHaveBeenCalledWith('/api/user/notify'))
    expect(await screen.findByText('Balance running low')).toBeInTheDocument()
  })

  it('renders nothing when the payload has no catalog', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: false },
    } as never)

    renderMatrix()

    await waitFor(() => expect(api.get).toHaveBeenCalled())
    expect(screen.queryByText('Balance running low')).not.toBeInTheDocument()
  })
})
