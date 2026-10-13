// @muw-owned
/**
 * TrendBucket 是心跳条上的一格：一段固定时长（24 小时窗口下 10 分钟、一周 1 小时、
 * 一月 6 小时）内该 (渠道, 模型) 的全部探测汇总。没有探测的时段后端也会返回一个
 * 全零桶（test_count = 0），前端据此画灰块。
 */
export type TrendBucket = {
  /** 桶起点（unix 秒，按桶宽对齐） */
  start: number
  test_count: number
  success_count: number
  client_error_count: number
  upstream_error_count: number
  moderation_count: number
  /** 桶内平均耗时（ms）；非管理员视角为 0 */
  avg_response_time: number
}

export type FailureBreakdownItem = {
  reason: string
  /** upstream / client / moderation；空 = 旧数据未分类或本次改动前的 upstream_fault */
  kind?: string
  count: number
}

export type ModelHealthRow = {
  channel_id: number
  channel_name: string
  model_name: string
  test_count: number
  success_count: number
  success_rate: number
  avg_response_time: number
  last_response_time: number
  last_test_time: number
  last_error: string
  /** 最近一次展示错误的归类,配合详情圆点分色 */
  last_error_kind?: string
  trend: TrendBucket[]
  user_traffic_count?: number
  client_error_count?: number
  /** 窗口内出现次数最多的失败原因（同文案合并，最多三条）；非管理员不下发 */
  top_errors?: FailureBreakdownItem[]
  upstream_error_count?: number
  moderation_count?: number
}

export type ChannelTestRecord = {
  id: number
  channel_id: number
  channel_name: string
  model_name: string
  success: boolean
  response_time: number
  error_reason: string
  error_kind?: string
  source?: string
  created_at: number
}

export type ModelHealthParams = {
  days?: number
  channel_id?: number
  q?: string
  unhealthy?: boolean
}

export type ChannelTestRecordsParams = {
  channel_id: number
  model?: string
  page?: number
  page_size?: number
}

export type ChannelTestRecordsResult = {
  records: ChannelTestRecord[]
  total: number
}
