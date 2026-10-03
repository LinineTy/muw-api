// @muw-owned
export type ProbeFlagStatus = 'tagged' | 'confirmed' | 'dismissed'

/** 一条测活命中：同一句极短话术在时间窗内跨多个模型。 */
export type ProbeFlag = {
  id: number
  user_id: number
  username: string
  token_name: string
  prompt_sample: string
  /** 命中的模型清单（逗号分隔） */
  models: string
  distinct_models: number
  request_count: number
  window_start: number
  window_end: number
  score: number
  status: ProbeFlagStatus
  remark: string
  created_at: number
}

export type Paged<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

export type ProbeGuardStats = {
  total: number
  status: Record<string, number>
}
