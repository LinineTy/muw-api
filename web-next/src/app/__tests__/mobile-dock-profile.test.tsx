// @muw-owned

import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { MobileDock } from '../mobile-dock'

/**
 * 移动端首页 Dock 的头像菜单必须走壳的开窗通路。
 *
 * 背景：`ProfileDropdown` 的菜单项默认走路由跳转，桌面/状态栏都传了 `onNavigate`
 * 把跳转交给壳；手机 Dock 曾经只传了 `onOpenPreferences`，于是点「个人资料」
 * 变成主层路由跳转 —— 壳里表现为页面不刷新、退不回来，要整页刷新才恢复。
 */

const hoisted = vi.hoisted(() => {
  const captured: { onNavigate?: (path: string) => void } = {}
  return { captured }
})

vi.mock('@/hooks/use-top-nav-links', () => ({ useTopNavLinks: () => [] }))
vi.mock('@/features/chat/hooks/use-chat-presets', () => ({
  useChatPresets: () => ({ chatPresets: [], serverAddress: '' }),
}))
vi.mock('@/features/notifications/components/notifications-dialog', () => ({
  NotificationsDialog: () => null,
  useUserNotifications: () => ({ data: { unread: 0 } }),
}))
vi.mock('@/components/config-drawer', () => ({ ConfigDrawer: () => null }))
vi.mock('@/components/layout/components/shell/preferences-dialog', () => ({
  PreferencesDialog: () => null,
}))
vi.mock('@/components/layout/components/shell/quick-links-dialog', () => ({
  QuickLinksDialog: () => null,
}))
vi.mock('@/components/layout/components/shell/third-party-dialog', () => ({
  ThirdPartyDialog: () => null,
}))
vi.mock('@/components/profile-dropdown', () => ({
  ProfileDropdown: (props: { onNavigate?: (path: string) => void }) => {
    hoisted.captured.onNavigate = props.onNavigate
    return (
      <button
        type='button'
        onClick={() => props.onNavigate?.('/profile')}
      >
        profile
      </button>
    )
  },
}))

type ShellHost = { __shellOpenWindow?: (url: string) => boolean }

describe('移动端 Dock 的头像菜单', () => {
  const host = window as unknown as ShellHost
  const previous = host.__shellOpenWindow

  beforeEach(() => {
    delete hoisted.captured.onNavigate
  })

  afterEach(() => {
    host.__shellOpenWindow = previous
  })

  it('把菜单跳转交给壳开窗，而不是主层路由', () => {
    const openWindow = vi.fn(() => true)
    host.__shellOpenWindow = openWindow

    render(<MobileDock />)
    fireEvent.click(screen.getByText('profile'))

    expect(hoisted.captured.onNavigate).toBeTypeOf('function')
    expect(openWindow).toHaveBeenCalledWith('/profile')
  })
})
