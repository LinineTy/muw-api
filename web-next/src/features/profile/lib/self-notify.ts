// @muw-owned
// 个人通知档案：通知矩阵与通道卡都要读它（类型目录 + 用户渠道 + 站点通道状态），
// 两处共用一个 query key，避免同一份数据各拉一次、也避免两边的「站点已关闭」判断走样。
import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api'

export type SelfNotifyType = {
  type: string
  title: string
  audience: 'user' | 'admin'
  trigger: string
  recipients: string
  editable: boolean
  channels: string[]
}

export type SelfNotifyChannel = {
  key: string
  enabled: boolean
  configured: boolean
  site_enabled: boolean
  detail: string
}

export type SelfNotifyProfile = {
  types: SelfNotifyType[]
  channels: SelfNotifyChannel[]
  notify_types: string[]
  matrix: Record<string, string[]>
}

export const SELF_NOTIFY_KEY = ['self-notify-profile'] as const

export function useSelfNotifyProfile() {
  return useQuery({
    queryKey: SELF_NOTIFY_KEY,
    queryFn: async () => {
      // 后端路由是 /api/user/notify；/api/user/self/notify 会落到管理员路由的
      // :id=「self」上，root 拿到的是错误体 ⇒ data 为 undefined。
      const response = await api.get<{
        success: boolean
        data: SelfNotifyProfile
      }>('/api/user/notify')
      // 形状不对时按「没有目录」处理（页面整块不渲染），不要把它升级成一条错误提示
      return response.data?.data ?? null
    },
  })
}
