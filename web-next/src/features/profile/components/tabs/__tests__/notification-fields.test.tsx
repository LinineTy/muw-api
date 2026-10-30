// @muw-owned
import { fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { normalizeUserSettings } from '../../../lib/user-settings'
import { NotificationFields } from '../notification-fields'

// 系统是否配了发信服务器：由 /api/status 提供，测试里可切换
const statusState = vi.hoisted(() => ({ smtpConfigured: true }))
// 站点层通道状态：默认全开，用例里按需关掉某条通道
const siteChannels = vi.hoisted(
  () => ({ disabled: [] as string[] })
)
vi.mock('../../../lib/self-notify', () => ({
  SELF_NOTIFY_KEY: ['self-notify-profile'],
  useSelfNotifyProfile: () => ({
    data: {
      types: [],
      channels: ['email', 'webhook', 'bark', 'gotify', 'web'].map((key) => ({
        key,
        enabled: true,
        configured: true,
        site_enabled: !siteChannels.disabled.includes(key),
        detail: '',
      })),
      notify_types: [],
      matrix: {},
    },
  }),
}))

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: { smtp_configured: statusState.smtpConfigured },
  }),
}))

const formWith = (json: Record<string, unknown>) =>
  normalizeUserSettings(JSON.stringify(json))

/** 取某一格通知方式（按标签文字定位），返回它内部的容器。 */
function channelCell(label: string) {
  const cell = screen.getByText(label).closest('button')
  if (!cell) throw new Error(`找不到「${label}」这一格`)
  return within(cell)
}

beforeEach(() => {
  siteChannels.disabled = []
})

describe('站点关闭的通道', () => {
  it('卡片上标出「站点已关闭」而不是「已配置」', () => {
    siteChannels.disabled = ['email']
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['email'] })}
        onFieldChange={() => {}}
      />
    )
    expect(channelCell('Email').getByText('Disabled site-wide')).toBeVisible()
    expect(channelCell('Email').queryByText('Configured')).toBeNull()
  })

  it('添加通道弹窗里同一条通道也带提示', () => {
    siteChannels.disabled = ['bark']
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['web'] })}
        onFieldChange={() => {}}
      />
    )
    fireEvent.click(screen.getByRole('button', { name: 'Add channel' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText('Disabled site-wide')).toBeVisible()
  })
})

describe('NotificationFields 按类型开关', () => {
  it("余额提醒只留一行轻量状态，开关与阈值收进弹窗", () => {
    const changes: Array<[string, unknown]> = []
    const form = formWith({ notify_types: ["email"] })
    render(
      <NotificationFields
        settings={form}
        onFieldChange={(field, value) => changes.push([field, value])}
      />
    )

    // 页面上只有状态胶囊，没有大开关和阈值输入框
    expect(screen.getByText("Balance alert is on")).toBeInTheDocument()
    expect(
      screen.queryByLabelText("Quota Warning Threshold")
    ).not.toBeInTheDocument()

    fireEvent.click(screen.getByText("Configure"))
    const toggle = screen.getByRole("switch", { name: "Low balance reminder" })
    expect(toggle).toBeChecked()
    fireEvent.click(toggle)
    expect(changes).toContainEqual(["quota_warning_enabled", false])
  })

  it("关掉后状态胶囊改为已关闭", () => {
    render(
      <NotificationFields
        settings={formWith({
          notify_types: ["email"],
          quota_warning_enabled: false,
        })}
        onFieldChange={() => {}}
      />
    )
    expect(screen.getByText("Balance alert is off")).toBeInTheDocument()
  })

  // 渠道通知与上游模型更新只对超级管理员展示
  it('普通用户看不到管理员专属的两项开关', () => {
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['email'] })}
        onFieldChange={() => {}}
      />
    )
    expect(
      screen.queryByRole('switch', { name: 'Channel notifications' })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('switch', { name: 'Upstream Model Updates' })
    ).not.toBeInTheDocument()
  })
})

describe('NotificationFields 通道小卡', () => {
  beforeEach(() => {
    statusState.smtpConfigured = true
  })

  // 只给「已经启用的通道」出卡：没启用的不占位置，收进「添加通道」弹窗
  it('只为已启用的通道出卡，未启用的不出现在页面上', () => {
    const form = formWith({ notify_types: ['email', 'web'] })
    render(<NotificationFields settings={form} onFieldChange={() => {}} />)

    expect(channelCell('Email').getByText('Not configured')).toBeInTheDocument()
    // 站内消息零配置，永远算已配置
    expect(channelCell('In-app').getByText('Configured')).toBeInTheDocument()
    expect(screen.queryByText('Webhook')).not.toBeInTheDocument()
    expect(screen.queryByText('Bark')).not.toBeInTheDocument()
    expect(screen.getByText('Add channel')).toBeInTheDocument()
  })

  // 2026-10-21 线上截图打回：账户根本没绑邮箱，界面却给「邮箱」打了「已配置」。
  it('账户没绑邮箱且没填通知邮箱时，邮箱通道显示未配置', () => {
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['email'] })}
        onFieldChange={() => {}}
      />
    )
    expect(channelCell('Email').getByText('Not configured')).toBeInTheDocument()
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
    fireEvent.click(screen.getByText('Email'))
    expect(
      screen.getByText(
        'The server has no mail sender configured, so email notifications cannot be delivered'
      )
    ).toBeInTheDocument()
  })
})

describe('NotificationFields 通道配置弹窗', () => {
  beforeEach(() => {
    statusState.smtpConfigured = true
  })

  it('点卡片才展开该通道的参数，参数不再平铺在页面上', () => {
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['bark', 'web'], bark_url: '' })}
        onFieldChange={() => {}}
      />
    )

    expect(screen.queryByLabelText('Bark Push URL')).not.toBeInTheDocument()
    expect(channelCell('Bark').getByText('Not configured')).toBeInTheDocument()

    fireEvent.click(screen.getByText('Bark'))
    expect(screen.getByLabelText('Bark Push URL')).toBeInTheDocument()
  })

  it('添加通道时选中的类型会追加进 notify_types', () => {
    const changes: Array<[string, unknown]> = []
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['web'] })}
        onFieldChange={(field, value) => changes.push([field, value])}
      />
    )

    fireEvent.click(screen.getByText('Add channel'))
    fireEvent.click(screen.getByText('Gotify'))

    expect(changes).toEqual([
      ['notify_types', ['web', 'gotify']],
      ['notify_type', 'web'],
    ])
    // 选完直接进配置弹窗
    expect(screen.getByLabelText('Gotify Server URL')).toBeInTheDocument()
  })

  it('站内消息不提供停用入口', () => {
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['web'] })}
        onFieldChange={() => {}}
      />
    )

    fireEvent.click(screen.getByText('In-app'))
    expect(screen.queryByText('Disable this channel')).not.toBeInTheDocument()
    expect(
      screen.getByText('In-app messages cannot be turned off')
    ).toBeInTheDocument()
  })

  it('停用通道后从 notify_types 里移除', () => {
    const changes: Array<[string, unknown]> = []
    render(
      <NotificationFields
        settings={formWith({ notify_types: ['email', 'web'] })}
        onFieldChange={(field, value) => changes.push([field, value])}
      />
    )

    fireEvent.click(screen.getByText('Email'))
    fireEvent.click(screen.getByText('Disable this channel'))

    expect(changes).toEqual([
      ['notify_types', ['web']],
      ['notify_type', 'web'],
    ])
  })
})
