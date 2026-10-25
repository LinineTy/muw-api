// @muw-owned
import { useEffect, useState } from 'react'

import { api } from '@/lib/api'

/**
 * 取「自己头像」的可用地址。
 *
 * 头像现在落私有目录、只有本人能取（`GET /api/user/avatar`），而 `<img src>` 带不上
 * Authorization 头 —— 直接写接口地址拿到的只会是 401。所以这里用 axios 把图片取成
 * blob，再转成 object URL 交给 <img>；同一地址只取一次，换头像（?v= 变了）才重新取。
 *
 * 非本接口的地址（第三方登录带回来的 http 头像、旧数据里的 /uploads/...）原样返回。
 */
const objectUrlCache = new Map<string, string>()
const pendingLoads = new Map<string, Promise<string | null>>()

function needsFetch(avatar: string): boolean {
  return avatar.startsWith('/api/user/avatar')
}

async function loadAvatar(avatar: string): Promise<string | null> {
  const cached = objectUrlCache.get(avatar)
  if (cached) return cached
  const pending = pendingLoads.get(avatar)
  if (pending) return pending

  const task = (async () => {
    try {
      const res = await api.get(avatar, { responseType: 'blob' })
      const url = URL.createObjectURL(res.data as Blob)
      objectUrlCache.set(avatar, url)
      return url
    } catch {
      // 没有头像（404）或会话失效：交给调用方渲染首字母兜底
      return null
    } finally {
      pendingLoads.delete(avatar)
    }
  })()
  pendingLoads.set(avatar, task)
  return task
}

export function useSelfAvatarSrc(avatar?: string): string | undefined {
  const [src, setSrc] = useState<string | undefined>(() =>
    avatar && !needsFetch(avatar) ? avatar : undefined
  )

  useEffect(() => {
    if (!avatar) {
      setSrc(undefined)
      return
    }
    if (!needsFetch(avatar)) {
      setSrc(avatar)
      return
    }
    let cancelled = false
    void loadAvatar(avatar).then((url) => {
      if (!cancelled) setSrc(url ?? undefined)
    })
    return () => {
      cancelled = true
    }
  }, [avatar])

  return src
}
