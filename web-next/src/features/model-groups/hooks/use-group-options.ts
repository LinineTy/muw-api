// @muw-owned
import { useQuery } from '@tanstack/react-query'

import { listModelGroups, listUserGroups } from '../api'

/**
 * 分组选择器的两个数据源（与「分组定价」页同一口径）：
 * - 用户组 = 真实用户在用的组 ∪ 配过倍率的组 ∪ 已有分配的组（身份维度）
 * - 模型组 = model_groups 注册表（渠道 group、令牌 group、日志 group 都是它）
 *
 * 不要退回 `/api/group/`：它返回 GroupRatio 的 key 集合，也就是分组拆开之前
 * 「用户组 + 模型组混在一起」的那份旧清单，而且之后新建的模型组不在里面。
 */
const STALE_TIME = 5 * 60 * 1000

export type GroupOptionsState = {
  groups: string[]
  isLoading: boolean
}

export function useUserGroupOptions(enabled = true): GroupOptionsState {
  const { data, isLoading } = useQuery({
    queryKey: ['user-group-options'],
    queryFn: async () => {
      const res = await listUserGroups()
      return res.success ? (res.data ?? []) : []
    },
    enabled,
    staleTime: STALE_TIME,
  })
  return { groups: data ?? [], isLoading }
}

export function useModelGroupOptions(enabled = true): GroupOptionsState {
  const { data, isLoading } = useQuery({
    queryKey: ['model-group-options'],
    queryFn: async () => {
      const res = await listModelGroups()
      return res.success ? (res.data ?? []).map((group) => group.name) : []
    },
    enabled,
    staleTime: STALE_TIME,
  })
  return { groups: data ?? [], isLoading }
}
