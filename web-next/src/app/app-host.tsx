// @muw-owned

import { useQueryClient } from '@tanstack/react-query'
import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import {
  Component,
  Suspense,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'

import { LoadingState } from '@/components/loading-state'
import { schedulePageBlockReveal } from '@/components/page-block-reveal'

import { ContentCompactContainer } from './content-compact'
import { AppInstanceProvider } from './instance-context'
import {
  resolveInstanceNavigation,
  type AppInstanceRouting,
} from './instance-navigation'
import { useAppInstancesStore, type AppInstance } from './instance-store'
import { getApp } from './manifest'
import { loadRouteTree } from './route-tree'

/** 宿主只关心这三项，其余实例状态由壳管理 */
export type HostInstance = Pick<AppInstance, 'id' | 'appId' | 'path' | 'params'>

function AppCrash({ error }: { error: unknown }) {
  return (
    <div className='flex h-full w-full flex-col items-center justify-center gap-2 p-6 text-center'>
      <p className='text-sm font-medium'>Something went wrong.</p>
      <p className='text-muted-foreground max-w-md truncate text-xs'>
        {error instanceof Error ? error.message : String(error)}
      </p>
    </div>
  )
}

/**
 * 组件级错误隔离：一个实例崩掉只崩它自己，不掀翻壳与其它实例。
 * （iframe 时代靠浏览器天然隔离，改成同进程渲染后必须自己做。）
 */
class AppErrorBoundary extends Component<
  { children: ReactNode },
  { error: unknown }
> {
  state: { error: unknown } = { error: null }

  static getDerivedStateFromError(error: unknown) {
    return { error }
  }

  render() {
    if (this.state.error !== null) {
      return <AppCrash error={this.state.error} />
    }
    return this.props.children
  }
}

/**
 * 应用宿主（组件化形态）：窗口内直接渲染应用组件，不再用 iframe。
 *
 * 每个实例拿到自己的 memory history —— 实例内部的跳转、查询串状态照旧走
 * 路由（页面组件无需改造），主层的地址栏不受影响。同一份路由表被多个实例
 * 共享：每实例状态都在 router 自身（location / matches / loaderData / context /
 * 订阅），route 对象上只有静态派生字段与幂等的懒加载标志。
 */
export function AppHost(props: { instance: HostInstance }) {
  return (
    <AppInstanceProvider
      value={{ id: props.instance.id, appId: props.instance.appId }}
    >
      <AppErrorBoundary>
        {/* 实例内容容器：与旧壳的窗口内容一致 —— @container/content 供页面做
            容器查询响应式，flex-col 让页面的 flex-1 撑满、分页器 footer 置底 */}
        <ContentCompactContainer
          data-testid='instance-content'
          className='@container/content flex h-full w-full flex-col overflow-y-auto overscroll-contain'
        >
          <Suspense fallback={<LoadingState className='h-full' />}>
            {getApp(props.instance.appId)?.entryPath ? (
              <InstanceRouter instance={props.instance} />
            ) : (
              <DirectView instance={props.instance} />
            )}
          </Suspense>
        </ContentCompactContainer>
      </AppErrorBoundary>
    </AppInstanceProvider>
  )
}

/**
 * 直接渲染应用组件（不套路由）。
 *
 * 新写的应用是纯组件，不依赖地址；老页面仍走 `InstanceRouter` 那条路。
 */
function DirectView(props: { instance: HostInstance }) {
  const app = getApp(props.instance.appId)
  // hooks 必须在 early return 之前：appId 变化时 this 组件的 hook 数量不能变
  const rootRef = useRef<HTMLDivElement>(null)
  // layout effect：块的延迟必须在首帧样式计算之前写好（见 schedulePageBlockReveal 说明）
  useLayoutEffect(() => {
    if (!app || !rootRef.current) return
    return schedulePageBlockReveal(rootRef.current)
  }, [app])
  if (!app) return null
  const Component = app.component
  return (
    <div
      ref={rootRef}
      data-page-enter='app'
      className='flex min-h-0 flex-1 flex-col'
    >
      <Component
        instanceId={props.instance.id}
        params={props.instance.params}
        setTitle={(title) =>
          useAppInstancesStore
            .getState()
            .syncPath(props.instance.id, props.instance.path, title)
        }
      />
    </div>
  )
}

type RouteTree = Awaited<ReturnType<typeof loadRouteTree>>

function InstanceRouter(props: { instance: HostInstance }) {
  const { instance } = props
  const queryClient = useQueryClient()
  // 路由表按需载入（它装着渲染外壳的路由，静态引用会成环）
  const [routeTree, setRouteTree] = useState<RouteTree | null>(null)
  // 已渲染出来的地址：实例内导航裁决要用它作「退回原地」的落点
  const currentHref = useRef(instance.path)

  useEffect(() => {
    let alive = true
    void loadRouteTree().then((tree) => {
      if (alive) setRouteTree(tree)
    })
    return () => {
      alive = false
    }
  }, [])

  // 落点判据见 `resolveInstanceNavigation`：整页级目标交主层（关窗 + 主层导航），
  // 属于别的应用就交壳切过去，其余留在本实例。
  const routing = useMemo<AppInstanceRouting>(() => {
    const routing: AppInstanceRouting = {
      id: instance.id,
      appId: instance.appId,
      currentHref: () => currentHref.current,
      requestNavigate: (href) => {
        const decision = resolveInstanceNavigation(href, instance.appId)
        if (decision.kind === 'stay') return false

        if (decision.kind === 'switch') {
          useAppInstancesStore
            .getState()
            .openApp(decision.app.id, { path: href, title: decision.app.title })
          return true
        }

        routing.leave(decision.href)
        return true
      },
      leave: (href) => {
        // 这个窗口已经渲染不了目标：先关掉它，再让主层导航过去
        useAppInstancesStore.getState().close(instance.id)
        const host = window as unknown as {
          __shellNavigate?: (href: string) => void
        }
        host.__shellNavigate?.(href)
      },
    }
    return routing
  }, [instance.id, instance.appId])

  const router = useMemo(() => {
    if (!routeTree) return null
    return createRouter({
      routeTree,
      context: { queryClient, appInstance: routing },
      history: createMemoryHistory({ initialEntries: [instance.path] }),
      defaultPreload: false,
    })
  }, [queryClient, routeTree, routing, instance.path])

  useEffect(() => {
    if (!router) return
    const sync = () => {
      currentHref.current = router.state.location.href
    }
    sync()
    return router.subscribe('onResolved', sync)
  }, [router])

  // 路由表是动态载入的：没到手之前给转圈，别让窗口空着
  if (!router) return <LoadingState className='h-full' />
  return <RouterProvider router={router} />
}
