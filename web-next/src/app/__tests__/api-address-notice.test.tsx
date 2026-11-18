// @muw-owned

import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  ackAddress,
  addressFingerprint,
  readAckedAddress,
} from '@/lib/api-address-ack'
import { useAuthStore } from '@/stores/auth-store'

import { ApiAddressNoticeDialog } from '../api-address-notice'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: { api_domains: ['api.example.com'] },
    loading: false,
  }),
}))

function signIn(api_label?: string) {
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'tester',
    role: 1,
    activated: true,
    api_label,
    api_domains: ['api.example.com'],
  })
}

beforeEach(() => {
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  localStorage.clear()
  useAuthStore.getState().auth.setUser(null)
})

describe('ApiAddressNoticeDialog', () => {
  it('shows the dedicated address and remembers it once confirmed', async () => {
    signIn('abc12345')
    const user = userEvent.setup()
    render(<ApiAddressNoticeDialog />)

    await screen.findByRole('dialog')
    expect(
      screen.getByText('https://abc12345.api.example.com')
    ).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Got it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(readAckedAddress()).toBe(
      addressFingerprint(['https://abc12345.api.example.com'])
    )

    // 再进一次不再打扰
    render(<ApiAddressNoticeDialog />)
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('comes back when the address changes', async () => {
    ackAddress(addressFingerprint(['https://abc12345.api.example.com']))
    signIn('zzzz9999')
    render(<ApiAddressNoticeDialog />)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(
      screen.getByText('https://zzzz9999.api.example.com')
    ).toBeInTheDocument()
  })

  it('stays quiet without a label or when already acknowledged', async () => {
    signIn(undefined)
    const { unmount } = render(<ApiAddressNoticeDialog />)
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByRole('dialog')).toBeNull()
    unmount()

    signIn('abc12345')
    ackAddress(addressFingerprint(['https://abc12345.api.example.com']))
    render(<ApiAddressNoticeDialog />)
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
