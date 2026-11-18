// @muw-owned

import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  ACK_SNOOZE_SECONDS,
  ackAddress,
  addressFingerprint,
  shouldShowAddressNotice,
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
const ADDRESS = `${SCHEME}://abc12345.api.example.com`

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
  it('shows the dedicated address on first open', async () => {
    signIn('abc12345')
    render(<ApiAddressNoticeDialog />)

    await screen.findByRole('dialog')
    expect(screen.getByText(ADDRESS)).toBeVisible()
  })

  it('snoozes for 30 days instead of disappearing forever', async () => {
    signIn('abc12345')
    const user = userEvent.setup()
    render(<ApiAddressNoticeDialog />)

    await screen.findByRole('dialog')
    // 不勾「不再提示」：直接确认只静默 30 天，手快的人一个月后还能再看到
    await user.click(screen.getByRole('button', { name: 'Got it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    const fingerprint = addressFingerprint([ADDRESS])
    expect(shouldShowAddressNotice('1', fingerprint)).toBe(false)
    expect(
      shouldShowAddressNotice(
        '1',
        fingerprint,
        Math.floor(Date.now() / 1000) + ACK_SNOOZE_SECONDS + 1
      )
    ).toBe(true)
  })

  it('remembers the address forever once "don\'t show again" is checked', async () => {
    signIn('abc12345')
    const user = userEvent.setup()
    render(<ApiAddressNoticeDialog />)

    await screen.findByRole('dialog')
    await user.click(screen.getByRole('checkbox'))
    await user.click(screen.getByRole('button', { name: 'Got it' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    const fingerprint = addressFingerprint([ADDRESS])
    const oneYearLater = Math.floor(Date.now() / 1000) + 365 * 24 * 60 * 60
    expect(shouldShowAddressNotice('1', fingerprint, oneYearLater)).toBe(false)
  })

  it('comes back when the address changes', async () => {
    ackAddress('1', addressFingerprint([ADDRESS]), true)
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
