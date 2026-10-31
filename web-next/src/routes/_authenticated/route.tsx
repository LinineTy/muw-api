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
import { createFileRoute, redirect } from '@tanstack/react-router'

import { matchAppByLegacyPath } from '@/app/manifest'
import { AuthenticatedLayout } from '@/components/layout'
import { resolveAuthentication } from '@/lib/auth-session'
import { useAuthStore } from '@/stores/auth-store'

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ location, context }) => {
    // The root guard may have skipped its refresh because no session hint was
    // present. That skip is an optimization for public pages and must not
    // decide a protected route, so resolve against the server before
    // redirecting. An in-memory session returns without a request.
    await resolveAuthentication()

    const { auth } = useAuthStore.getState()

    if (!auth.user || !auth.accessToken) {
      throw redirect({
        to: '/sign-in',
        search: { redirect: location.href },
      })
    }

    // 激活制下未激活（临时）账号只能访问激活页，其余登录态页面一律拦回。
    if (auth.user && auth.user.activated === false) {
      throw redirect({ to: '/activate', replace: true })
    }

    // 主层的旧控制台路径一律回壳：`/next` 是唯一入口，旧的多窗口壳已退场。
    // 壳内实例（context.appInstance 存在）照旧渲染自己的路由，不受影响。
    if (!context.appInstance) {
      const pathname = location.pathname
      const inShell =
        pathname === '/next' || pathname.startsWith('/next/')
      if (!inShell) {
        const app = matchAppByLegacyPath(pathname)
        throw redirect({
          to: '/next',
          // path 让深链落到具体位置（如设置里的某一项），实例内导航前会被丢掉
          search: app
            ? { app: app.id, path: location.pathname + location.searchStr }
            : {},
          replace: true,
        })
      }
    }
  },
  component: AuthenticatedLayout,
})
