// @muw-owned
export type ProbeFlagStatus = 'tagged' | 'confirmed' | 'dismissed'

/** 判据来源：prompt_scan = 同一句极短话术跨多个模型；cadence = 长时间机器节律。 */
export type ProbeFlagKind = 'prompt_scan' | 'cadence'

/** 一条测活命中。 */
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
  kind: ProbeFlagKind
  /** 节律判据的证据摘要（JSON 字符串；话术扫描为空串） */
  evidence: string
  created_at: number
}

/** probe_flags.evidence 解析后的形状（字段可能缺，一律按可选读）。 */
export type CadenceEvidence = {
  span_minutes?: number
  requests?: number
  median_interval_seconds?: number
  max_gap_seconds?: number
  distinct_prompts?: number
  distinct_models?: number
  models?: string[]
  non_stream_percent?: number
  samples?: string[]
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
