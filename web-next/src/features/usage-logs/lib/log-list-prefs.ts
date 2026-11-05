// @muw-owned
import { useCallback } from 'react'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

/** 使用日志页的显示偏好，存在用户 setting 里（换设备也跟着走）。 */
export interface LogListPrefs {
  /** 是否把「系统拦截」类日志一起列出来；默认不列。 */
  show_system_reject?: boolean
}

export function parseLogListPrefs(
  raw: string | null | undefined
): LogListPrefs {
  if (!raw) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {}
    }
    return parsed as LogListPrefs
  } catch {
    return {}
  }
}

export function serializeLogListPrefs(prefs: LogListPrefs): string {
  return JSON.stringify(prefs)
}

/**
 * 读/写「显示系统拦截」开关。写入先落本地（列表立刻刷新），再存到账户；
 * 存失败就回滚，避免界面显示的和账户里存的不一致。
 */
export function useShowSystemRejectPreference(): {
  showSystemReject: boolean
  setShowSystemReject: (value: boolean) => Promise<void>
} {
  const user = useAuthStore((state) => state.auth.user)
  const setUser = useAuthStore((state) => state.auth.setUser)
  const showSystemReject =
    parseLogListPrefs(user?.log_list_prefs).show_system_reject === true

  const setShowSystemReject = useCallback(
    async (value: boolean) => {
      if (!user) return
      const serialized = serializeLogListPrefs({
        ...parseLogListPrefs(user.log_list_prefs),
        show_system_reject: value,
      })
      setUser({ ...user, log_list_prefs: serialized })
      try {
        const res = await api.put('/api/user/self', {
          log_list_prefs: serialized,
        })
        if (!res.data?.success) {
          throw new Error(res.data?.message || 'failed to save preference')
        }
      } catch {
        setUser(user)
      }
    },
    [setUser, user]
  )

  return { showSystemReject, setShowSystemReject }
}
