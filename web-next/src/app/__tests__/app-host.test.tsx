// @muw-owned

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactElement } from 'react'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import { useAuthStore } from '@/stores/auth-store'

import { AppHost } from '../app-host'
import { useAppInstancesStore } from '../instance-store'
import { loadRouteTree } from '../route-tree'

// 宿主经 routeTree 会拉进全部页面，其中含图表库：vchart 的 ESM 构建是
// bundler-only（内部相对导入无扩展名），node 直接解析会失败，这里统一替身。
vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))
vi.mock('@visactor/vchart', () => ({
  ThemeManager: { setCurrentTheme: vi.fn(), registerTheme: vi.fn() },
}))
vi.mock('@visactor/vchart/esm/theme/color-scheme/builtin/default', () => ({
  dataScheme: [],
}))

/** 实例内容是异步挂载的（路由表按需载入），等它的容器真正长出孩子 */
async function waitForInstanceContent(scope: Element | null) {
  await waitFor(() => {
    const host = scope?.querySelector('[data-testid="instance-content"]')
    expect(host?.children.length ?? 0).toBeGreaterThan(0)
  })
}

function renderInQueryClient(ui: ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>
  )
}

// 路由表装着全部页面，按需载入在测试里可能超过默认等待时间；先预载一次
beforeAll(async () => {
  await loadRouteTree()
}, 120_000)

describe('应用宿主（组件化形态）', () => {
  it('实例内渲染页面内容，且不挂站点骨架', async () => {
    const { container } = renderInQueryClient(
      <AppHost
        instance={{ id: 'inst-1', appId: 'keys', path: '/keys', params: {} }}
      />
    )

    await waitForInstanceContent(container)

    // 布局层被短路：侧栏 / 顶栏都不进实例
    expect(container.querySelector('[data-slot="sidebar"]')).toBeNull()
    expect(container.querySelector('header')).toBeNull()
  })

  it('窗口里的 500 错误页点「返回首页」：关窗口 + 主层回首页，不把整页塞进窗口', async () => {
    const close = vi.spyOn(useAppInstancesStore.getState(), 'close')
    const shellNavigate = vi.fn()
    const host = window as unknown as {
      __shellNavigate?: (href: string) => void
    }
    const previousNavigate = host.__shellNavigate
    host.__shellNavigate = shellNavigate
    useAuthStore.setState((state) => ({
      ...state,
      auth: {
        ...state.auth,
        user: { id: 1, username: 'tester', role: 100 } as never,
        accessToken: 'test-token',
      },
    }))

    const { container } = renderInQueryClient(
      <AppHost
        instance={{
          id: 'inst-500',
          appId: 'keys',
          path: '/errors/internal-server-error',
          params: {},
        }}
      />
    )

    // 窗口里先长出 500 错误页（这里就是报告里的那一步）
    const button = await screen.findByText('Back to Home', undefined, {
      timeout: 10_000,
    })
    fireEvent.click(button)

    // 交壳：关掉窗口 + 主层去首页；实例自己不再导航，整页不落进窗口
    await waitFor(() => expect(close).toHaveBeenCalledWith('inst-500'))
    expect(shellNavigate).toHaveBeenCalledWith('/')
    expect(container.querySelector('[data-slot="public-layout"]')).toBeNull()

    host.__shellNavigate = previousNavigate
    close.mockRestore()
    useAuthStore.setState((state) => ({
      ...state,
      auth: { ...state.auth, user: null, accessToken: null },
    }))
  })

  it('两个实例并存：各自渲染自己的页面，互不影响', async () => {
    const { container } = renderInQueryClient(
      <div>
        <div data-testid='a'>
          <AppHost
            instance={{ id: 'a', appId: 'keys', path: '/keys', params: {} }}
          />
        </div>
        <div data-testid='b'>
          <AppHost
            instance={{
              id: 'b',
              appId: 'profile',
              path: '/profile',
              params: {},
            }}
          />
        </div>
      </div>
    )

    await waitForInstanceContent(container.querySelector('[data-testid="a"]'))
    await waitForInstanceContent(container.querySelector('[data-testid="b"]'))

    const a = container.querySelector('[data-testid="a"]')?.innerHTML ?? ''
    const b = container.querySelector('[data-testid="b"]')?.innerHTML ?? ''
    expect(a).not.toBe(b)
  })
})
