// @muw-owned
import { render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { NotificationFields } from '../notification-fields'
import { normalizeUserSettings } from '../../../lib/user-settings'

// 系统是否配了发信服务器：由 /api/status 提供，测试里可切换
const statusState = vi.hoisted(() => ({ smtpConfigured: true }))
vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: { smtp_configured: statusState.smtpConfigured } }),
}))

const formWith = (json: Record<string, unknown>) =>
  normalizeUserSettings(JSON.stringify(json))

/** 取某一格通知方式（按标签文字定位），返回它内部的容器。 */
function channelCell(label: string) {
  const cell = screen.getByText(label).closest('button')
  if (!cell) throw new Error(`找不到「${label}」这一格`)
  return within(cell)
}

describe('NotificationFields 配置状态', () => {
  beforeEach(() => {
    statusState.smtpConfigured = true
  })

  // 2026-10-21 线上截图打回：账户根本没绑邮箱，界面却给「邮箱」打了「已配置」。
  it('账户没绑邮箱且没填通知邮箱时，邮箱通道显示未配置', () => {
    const form = formWith({ notify_types: ['email', 'web'] })
    render(<NotificationFields settings={form} onFieldChange={() => {}} />)

    expect(channelCell('Email').getByText('Not configured')).toBeInTheDocument()
    // 站内消息零配置，永远算已配置
    expect(channelCell('In-app').getByText('Configured')).toBeInTheDocument()
  })

  it('填了通知邮箱后，邮箱通道变为已配置', () => {
    const form = formWith({
      notify_types: ['email', 'web'],
      notification_email: 'me@example.com',
    })
    render(<NotificationFields settings={form} onFieldChange={() => {}} />)

    expect(channelCell('Email').getByText('Configured')).toBeInTheDocument()
  })

  // 用户填了邮箱，但系统根本没配发信服务器 ⇒ 邮件照样发不出去，不能显示已配置
  it('系统没配发信时，即使填了邮箱也算未配置并给出提示', () => {
    statusState.smtpConfigured = false
    const form = formWith({
      notify_types: ['email'],
      notification_email: 'me@example.com',
    })
    render(<NotificationFields settings={form} onFieldChange={() => {}} />)

    expect(channelCell('Email').getByText('Not configured')).toBeInTheDocument()
    expect(
      screen.getByText(
        'The server has no mail sender configured, so email notifications cannot be delivered'
      )
    ).toBeInTheDocument()
  })

  it('勾了 Bark 但没填地址时显示未配置（切到该通道会展开输入框）', () => {
    const form = formWith({ notify_types: ['bark', 'web'], bark_url: '' })
    render(<NotificationFields settings={form} onFieldChange={() => {}} />)

    expect(channelCell('Bark').getByText('Not configured')).toBeInTheDocument()
    expect(screen.getByLabelText('Bark Push URL')).toBeInTheDocument()
  })
})
