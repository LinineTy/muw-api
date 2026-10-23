// @muw-owned
import { render, screen } from '@testing-library/react'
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

vi.mock('@/components/layout/components/os-shell/os-open', () => ({
  useOsShellNavigate: () => () => {},
}))

import { CommandMenu } from '../command-menu'

describe('CommandMenu 取侧边栏视图的导航', () => {
  it('只渲染视图里给出的那一页，不再自己兜一份全量导航', () => {
    render(<CommandMenu />)
    expect(screen.getByText('Allowed Page')).toBeInTheDocument()
  })
})
