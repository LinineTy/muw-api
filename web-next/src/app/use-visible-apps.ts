// @muw-owned

import { useMemo } from 'react'

import { useSidebarModuleGate } from '@/hooks/use-sidebar-config'
import { useStatus } from '@/hooks/use-status'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { APP_MANIFEST } from './manifest'
import type { AppEntry, AppScope } from './types'

/**
 * 当前视图下可见的应用：按角色门槛与模块开关过滤。
 *
 * 与侧栏项共用同一套语义（admin 配置为准、用户配置只能再收窄），只是判据从
 * 「URL → 模块」换成清单里直接携带的模块键。
 */
export function useVisibleApps(scope: AppScope): AppEntry[] {
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const moduleGate = useSidebarModuleGate()
  const { status } = useStatus()

  return useMemo(() => {
    const role = userRole ?? ROLE.GUEST
    return APP_MANIFEST.filter((app) => {
      if (app.scope !== scope) return false
      const required = app.visibility?.requiredRole
      if (required !== undefined && role < required) return false
      const flag = app.visibility?.statusFlag
      if (flag && status?.[flag] === false) return false
      const module = app.visibility?.module
      if (module) return moduleGate(module.section, module.module)
      return true
    }).sort((a, b) => a.title.localeCompare(b.title, 'en'))
  }, [userRole, moduleGate, scope, status])
}
