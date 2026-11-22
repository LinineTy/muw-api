// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { useAuthStore } from '@/stores/auth-store'

import type { OAuthConsentPreview } from '../api'
import { getConsentPreview } from '../api'
import { OAuthConsentPage } from '../consent-page'

vi.mock('../api', () => ({
  getConsentPreview: vi.fn(),
  submitConsentDecision: vi.fn(),
}))

vi.mock('@/features/security/api', () => ({
  getAccessTokenScopes: vi.fn(() =>
    Promise.resolve({
      resources: [
        {
          resource: 'model',
          label_key: 'Models',
          actions: [{ action: 'read', label_key: 'View', description_key: '' }],
        },
      ],
    })
  ),
}))

// 页面本身不依赖路由，只有 AuthLayout 的返回链接用 Link；给它一个普通节点即可。
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<Record<string, unknown>>()
  return {
    ...actual,
    Link: ({ children }: { children?: ReactNode }) => <span>{children}</span>,
  }
})

const PREVIEW: OAuthConsentPreview = {
  client_id: 'muw_example',
  client_name: 'Example app',
  description: '',
  owner_username: 'someone',
  redirect_host: 'app.example.com',
  scopes: ['openid', 'profile', 'model:read'],
  prompt: '',
}

function mount() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  })
  render(
    <QueryClientProvider client={client}>
      <OAuthConsentPage request='req-1' />
    </QueryClientProvider>
  )
}

describe('OAuthConsentPage', () => {
  beforeEach(() => {
    vi.mocked(getConsentPreview).mockReset()
    useAuthStore.getState().auth.setUser({ id: 1, username: 'tester', role: 1 })
  })

  // 曾经把 useScopeCatalogLabels 放在「preview 未到」的早返回之后：
  // preview 到达时 Hook 数量变化，React 直接抛错，整页打不开。
  it('renders the requested scopes once the preview arrives', async () => {
    vi.mocked(getConsentPreview).mockResolvedValue(PREVIEW)
    mount()

    expect(
      await screen.findByText('Example app wants to sign you in')
    ).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }))

    expect(
      screen.getByText('Confirm that you are signed in to this site')
    ).toBeInTheDocument()
    expect(
      screen.getByText('Read your username, display name and avatar')
    ).toBeInTheDocument()
    expect(await screen.findByText('Models · View')).toBeInTheDocument()
  })
})
