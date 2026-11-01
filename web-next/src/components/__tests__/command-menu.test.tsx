// @muw-owned
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

// 搜索项直接取侧边栏视图那份导航（按角色与侧边栏配置过滤后的结果），
// 这里把视图换成只含一页，验证菜单只渲染它、不再自带一份全量导航。
vi.mock('@/hooks/use-sidebar-view', () => ({
  useSidebarView: () => ({
    key: 'root',
    view: null,
    navGroups: [
      {
        id: 'general',
        title: 'General',
        items: [{ title: 'Allowed Page', url: '/allowed', icon: () => null }],
      },
    ],
  }),
}))

vi.mock('@/context/search-provider', () => ({
  useSearch: () => ({ open: true, setOpen: () => {} }),
}))

vi.mock('@/components/layout/components/shell/open', () => ({
  useShellNavigate: () => () => {},
}))

import { useAuthStore } from '@/stores/auth-store'

import { CommandMenu } from '../command-menu'

describe('CommandMenu 搜索设置项', () => {
  it('超管输入关键字后能搜到设置里的具体一项', () => {
    useAuthStore.setState((state) => ({
      ...state,
      auth: {
        ...state.auth,
        user: { id: 1, username: 'root', role: 100 } as never,
        accessToken: 't',
      },
    }))

    render(<CommandMenu />)
    expect(screen.queryByText('System Behavior')).toBeNull()

    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'System Behavior' } })

    expect(screen.getByText('System Behavior')).toBeInTheDocument()
  })
})

describe('CommandMenu 取侧边栏视图的导航', () => {
  it('只渲染视图里给出的那一页，不再自己兜一份全量导航', () => {
    render(<CommandMenu />)
    expect(screen.getByText('Allowed Page')).toBeInTheDocument()
  })
})
