// @muw-owned
/** 模型组：用户组可用它、渠道按它分配模型；倍率仍是 (用户组, 模型组) 的二维表。 */
export type ModelGroup = {
  id: number
  name: string
  display_name: string
  remark: string
  enabled: boolean
  model_count: number
  assignment_count: number
  created_at: number
  updated_at: number
}

/** 一条渠道 × 模型组 × 模型的分配：关掉 = 这条渠道不再为该组服务这个模型。 */
export type Assignment = {
  channel_id: number
  channel_name: string
  model_group_id: number
  group_name: string
  model_name: string
  enabled: boolean
  priority: number | null
  weight: number
  tag: string | null
}

export type ApiResult<T> = { success: boolean; message?: string; data?: T }
