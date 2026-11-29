// @muw-owned

import {
  createMemoryHistory,
  createRootRouteWithContext,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { fireEvent, render, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import type { AppInstanceRouting } from '../instance-navigation'
import { useBackHome } from '../use-back-home'

function Harness() {
  const backHome = useBackHome()
  return (
    <button type='button' onClick={backHome}>
      home
    </button>
  )
}

const rootRoute = createRootRouteWithContext<{
  appInstance?: AppInstanceRouting
}>()({ component: Harness })

const routeTree = rootRoute

function makeRouter(
  context: { appInstance?: AppInstanceRouting },
  initialPath = '/'
) {
  return createRouter({
    routeTree,
    context,
    history: createMemoryHistory({ initialEntries: [initialPath] }),
  })
}

describe('「返回首页」的落点', () => {
  it('窗口里交壳处理：关窗口 + 主层导航，实例内不再跳转', async () => {
    const leave = vi.fn()
    const router = makeRouter(
      {
        appInstance: {
          id: 'inst-1',
          appId: 'keys',
          currentHref: () => '/keys',
          requestNavigate: () => false,
          leave,
        },
      },
      '/keys'
    )
    const { getByText } = render(<RouterProvider router={router} />)
    await waitFor(() => expect(getByText('home')).toBeTruthy())

    fireEvent.click(getByText('home'))

    await waitFor(() => expect(leave).toHaveBeenCalledWith('/'))
    // 实例自己的历史没动：整页首页不会渲染进窗口
    expect(router.state.location.pathname).toBe('/keys')
  })

  it('主层里就是普通跳转到首页', async () => {
    const router = makeRouter({}, '/elsewhere')
    const { getByText } = render(<RouterProvider router={router} />)
    await waitFor(() => expect(getByText('home')).toBeTruthy())

    fireEvent.click(getByText('home'))

    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
  })
})
