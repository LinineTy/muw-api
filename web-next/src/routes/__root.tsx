/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQueryClient, type QueryClient } from '@tanstack/react-query'
import { ReactQueryDevtools } from '@tanstack/react-query-devtools'
import {
  createRootRouteWithContext,
  Outlet,
  redirect,
  useNavigate,
  useRouterState,
} from '@tanstack/react-router'
import { TanStackRouterDevtools } from '@tanstack/react-router-devtools'
import { useEffect } from 'react'

import { useInAppInstance } from '@/app/instance-context'
import type { AppInstanceRouting } from '@/app/instance-navigation'
import { PageEnter } from '@/components/page-enter'
import { Toaster } from '@/components/ui/sonner'
import { ThemeCustomizationProvider } from '@/context/theme-customization-provider'
import { saveAffiliateCode } from '@/features/auth/lib/storage'
import { GeneralError } from '@/features/errors/general-error'
import { NotFoundError } from '@/features/errors/not-found-error'
import { getSetupStatus } from '@/features/setup/api'
import { useSystemConfig } from '@/hooks/use-system-config'
import {
  APP_LOADING_TIMING,
  msUntilLettersGone,
  msUntilRoundGone,
  readSplashRound,
} from '@/lib/app-loading'
import { markAppVisible } from '@/lib/app-visible'
import {
  bootstrapAuthentication,
  clearAuthenticatedClientState,
  clearAuthentication,
} from '@/lib/auth-session'
import { subscribeAuthSessionEvents } from '@/lib/auth-session-sync'
import { resolveLegacyRoute } from '@/lib/legacy-route'
import { useAppBackground } from '@/lib/use-app-background'
import { useAuthStore } from '@/stores/auth-store'

/** 未匹配路由的整页 404：与 /(errors)/404 同一套入场 */
function RootNotFound() {
  return (
    <PageEnter>
      <NotFoundError />
    </PageEnter>
  )
}
/** 错误页不需要首屏占位:进来立刻撤掉,别让它靠 10s 兜底才消失 */
function RootErrorComponent(props: { error?: unknown }) {
  useEffect(() => {
    document.querySelector('#app-loading')?.remove()
    markAppVisible()
  }, [])
  return (
    <PageEnter>
      <GeneralError error={props.error} />
    </PageEnter>
  )
}

/**
 * 壳内实例只出内容：站点骨架（主题容器 / Toaster / 调试面板）与首屏占位、
 * 会话订阅这些「整页只该有一份」的副作用都留在主层。
 */
function RootComponent() {
  const inAppInstance = useInAppInstance()
  if (inAppInstance) return <Outlet />
  return <HostRootComponent />
}

function HostRootComponent() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const routerStatus = useRouterState({ select: (state) => state.status })

  // Load system configuration (logo, system name, etc.) from backend
  useSystemConfig({ autoLoad: true })
  // 把后台配置的全局背景图同步到 body 内联 CSS 变量(液态玻璃预设消费)
  useAppBackground()

  // 首屏占位(index.html 里的 #app-loading,os 窗体里则是滚动圆)到这里才撤:
  // 挂载 + 首个路由解析完成前页面只有它,撤早了就是「壁纸全空 + 顶部进度条」。
  //
  // ⚠️ 一轮「逐字轮播」必须播完再放行:加载再快也不许在单轮中途抽走占位 ——
  // 一轮 = 全部字浮起 + 逐字消失,不看这是第几次打开、第几轮。
  // 若正好落在两轮之间的空白停顿里(屏上没有动画),则 hold = 0,立刻淡出。
  useEffect(() => {
    if (routerStatus !== 'idle') return
    const splash = document.querySelector<HTMLElement>('#app-loading')
    // 没有占位（已撤过占位 / 内嵌形态）：屏上没有东西挡着，立刻放行入场
    if (!splash) {
      markAppVisible()
      return
    }

    // ⚠️ 锚点必须用内联占位量到的「首帧 + 末字落定」,不能拿 performance.now() 直接减一轮:
    // 动画的时钟从浏览器首次渲染起算、performance.now() 从导航起算,冷加载时两者差上百
    // 毫秒到一秒多,直接减就会把这一轮截断(2026-09-22 线上实测:热加载被切末字、
    // reduce-motion 下整轮一闪而过)。无动画时改用最短留屏时长。
    const letterCount = splash.querySelectorAll('.brand span').length
    const round = readSplashRound()
    // 逐字动画是轮播的:「当前这一轮」= 全部浮起 + 逐字消失。正处在半途就等它走完;
    // 已经落在两轮之间的空白里,屏上没有动画可截断,立刻放行。
    // ⚠️ 优先按字自己跑到哪一帧量（WAAPI）：按 wall clock 推算会差出上百毫秒，
    // 撤场的 420ms 淡出里就会露出还没淡完的字（「底透了、字还在飘」）。量不到（减少动效 /
    // 环境不支持）再退回时钟估算。
    const hold = msUntilLettersGone() ?? msUntilRoundGone(round, letterCount)

    let removeTimer: number | undefined
    const leaveTimer = window.setTimeout(() => {
      const el = document.querySelector<HTMLElement>('#app-loading')
      if (!el) return
      // 占位底色不透明、壁纸一直画在它底下（见 index.css 的 .app-loading-backdrop 说明）：
      // 这里只负责淡出，不再临时开关背景层 —— 中途开关会让壁纸晚一帧才画出来，看着像「跳」。
      el.classList.add('app-loading-leave')
      // 入场动画与占位淡出同时开始：此刻屏上已无字、底色正透出去，
      // 底下内容正好浮上来。早一刻会被占位挡住，晚一刻就是空屏一拍。
      markAppVisible()
      removeTimer = window.setTimeout(() => {
        document.querySelector('#app-loading')?.remove()
      }, APP_LOADING_TIMING.fadeMs)
    }, hold)

    return () => {
      window.clearTimeout(leaveTimer)
      if (removeTimer !== undefined) window.clearTimeout(removeTimer)
    }
  }, [routerStatus])

  useEffect(() => {
    const aff = new URLSearchParams(window.location.search).get('aff')?.trim()
    if (aff) {
      saveAffiliateCode(aff)
    }
  }, [])

  useEffect(
    () =>
      useAuthStore.subscribe((state, previousState) => {
        const sid = state.auth.session?.sid
        const previousSID = previousState.auth.session?.sid
        if (sid !== previousSID) {
          queryClient.clear()
        }
      }),
    [queryClient]
  )

  useEffect(
    () =>
      subscribeAuthSessionEvents((event) => {
        const currentSID = useAuthStore.getState().auth.session?.sid

        if (event.kind === 'authenticated') {
          if (event.sid === currentSID) return
          if (currentSID) {
            clearAuthentication(false)
          }
          window.location.reload()
          return
        }

        if (currentSID && event.sid === currentSID) {
          clearAuthenticatedClientState(queryClient, false)
          void navigate({ to: '/sign-in', replace: true })
        }
      }),
    [navigate, queryClient]
  )

  return (
    <ThemeCustomizationProvider>
      <Outlet />
      <Toaster closeButton duration={5000} position='top-center' richColors />
      {import.meta.env.MODE === 'development' && (
        <>
          <ReactQueryDevtools buttonPosition='bottom-left' />
          <TanStackRouterDevtools position='bottom-right' />
        </>
      )}
    </ThemeCustomizationProvider>
  )
}

// 同一页面会话内避免重复检查；刷新后重新校验当前服务实例。
let setupStatusChecked = false

export const Route = createRootRouteWithContext<{
  queryClient: QueryClient
  /** 壳内实例的裁决能力;主层为 undefined */
  appInstance?: AppInstanceRouting
}>()({
  // 应用初始化与路由解析前统一校验会话
  beforeLoad: async ({ location, cause, context }) => {
    // 壳内实例的跳转裁决:目标属于别的应用就交壳切换,本次实例内导航取消
    const instance = context.appInstance
    if (
      instance &&
      cause !== 'preload' &&
      instance.requestNavigate(location.href)
    ) {
      throw redirect({ href: instance.currentHref(), replace: true })
    }

    // 旧路径重定向只在真导航时做:预加载(悬停/聚焦链接,defaultPreload:'intent')
    // 同样会走 beforeLoad,那时抛 redirect 等于「鼠标划过就把页面带走」
    if (cause !== 'preload') {
      const legacyTarget = resolveLegacyRoute(location.href)
      if (legacyTarget) {
        throw redirect({ href: legacyTarget, replace: true })
      }
    }

    const pathname = location?.pathname || ''
    const needsSetupCheck =
      !setupStatusChecked && !pathname.startsWith('/setup')
    const authBootstrap = bootstrapAuthentication()

    // 只检查 setup 状态（如果需要）
    if (needsSetupCheck) {
      const [status] = await Promise.all([
        getSetupStatus().catch((error) => {
          if (import.meta.env.DEV) {
            // eslint-disable-next-line no-console
            console.warn('[root.beforeLoad] setup status check failed', error)
          }
          return null
        }),
        authBootstrap,
      ])

      if (status?.success && status.data) {
        if (!status.data.status) {
          throw redirect({ to: '/setup' })
        }
        setupStatusChecked = true
      }
    } else {
      await authBootstrap
    }
  },
  component: RootComponent,
  notFoundComponent: RootNotFound,
  errorComponent: RootErrorComponent,
})
