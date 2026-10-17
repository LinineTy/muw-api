// @muw-owned

/** 代理实体：一条出口一行，账户通过 setting.proxy_id 引用。 */
export type ProxyRecord = {
  id: number
  name: string
  type: string
  host: string
  port: number
  username: string
  password?: string
  enabled: boolean
  remark: string
  last_probe_at: number
  last_probe_ms: number
  last_probe_ok: boolean
  last_connect_ok: boolean
  last_connect_ms: number
  last_connect_at: number
  last_error: string
  fail_streak: number
  probe_method: string
  probe_sources: string
  probe_results: string
  created_at: number
  updated_at: number
}

/** 列表项：后端额外带上掩码地址与被引用账户数。 */
export type ProxyListItem = ProxyRecord & {
  url: string
  host_port: string
  has_auth: boolean
  referenced_count: number
}

export type ProxyPayload = {
  url?: string
  name?: string
  type?: string
  host?: string
  port?: number
  username?: string
  password?: string
  remark?: string
  enabled?: boolean
  probe_method?: string
  probe_sources?: string
}

/** 逐靶子探测结果（后端 probe_results 那列的 JSON）。 */
export type ProxyProbeResult = {
  target: string
  ok: boolean
  ms: number
  error: string
  fallback: boolean
}

/** 回填任务的汇总（系统任务 result 的形态）。 */
export type ProxyBackfillSummary = {
  scanned: number
  created: number
  reused: number
  linked: number
  skipped: number
  failed: number
}

/** 回填任务：走系统任务框架，接口只回 task_id，结果要按 id 回读。 */
export type ProxyBackfillTask = {
  task_id: string
  status?: 'pending' | 'running' | 'succeeded' | 'failed'
  result?: ProxyBackfillSummary | null
  error?: string
}
