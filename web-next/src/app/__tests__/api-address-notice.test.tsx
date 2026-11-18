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

// status 必须是稳定引用：每次 render 造新对象会让弹窗的 effect 反复触发、关不掉。
const STABLE_STATUS = { api_domains: ['api.example.com'] }
vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: STABLE_STATUS, loading: false }),
}))

// 地址协议跟随页面：jsdom 跑在 http://localhost 下。
const SCHEME = window.location.protocol === 'http:' ? 'http' : 'https'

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
  it('confirms once and remembers the address', async () => {
    signIn('abc12345')
    const user = userEvent.setup()
    render(<ApiAddressNoticeDialog />)

    await screen.findByRole('dialog')
    expect(
      screen.getByText(`${SCHEME}://abc12345.api.example.com`)
    ).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Got it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(readAckedAddress('1')).toBe(
      addressFingerprint([`${SCHEME}://abc12345.api.example.com`])
    )

    // 再次挂载（下次打开应用）不再打扰
    render(<ApiAddressNoticeDialog />)
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('comes back when the address changes', async () => {
    ackAddress(
      '1',
      addressFingerprint([`${SCHEME}://abc12345.api.example.com`])
    )
    signIn('zzzz9999')
    render(<ApiAddressNoticeDialog />)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    expect(
      screen.getByText(`${SCHEME}://zzzz9999.api.example.com`)
    ).toBeVisible()
  })

  it('stays quiet without a label', async () => {
    signIn(undefined)
    render(<ApiAddressNoticeDialog />)
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
