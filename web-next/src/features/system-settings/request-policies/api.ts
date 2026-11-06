import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type PolicyConfig = {
  options: Record<string, string>
}
export type PolicyDecision = { action: string; reason: string; source: string }
export type PolicyEvent = {
  attempt: number
  channel_id?: number
  channel_name?: string
  // 本次尝试实际使用的账户（走渠道自身 key 列的渠道没有这两项）。
  account_id?: number
  account_name?: string
  group?: string
  rule?: string
  status?: number
  error_code?: string
  error_source?: string
  // 多 key 时本次用到第几把（从 1 起）以及密钥尾号；单 key 不出现。
  key_index?: number
  key_hint?: string
  // 限流退避实际等了多少毫秒。
  backoff_ms?: number
  // 这次失败之后剩余的全局重试额度。
  budget_left?: number
  elapsed_ms: number
  decision: PolicyDecision
  health?: string
}
type Response<T> = { success: boolean; message?: string; data: T }
export async function getPolicyConfig() {
  const response = await api.get<Response<PolicyConfig>>(
    '/api/option/request_policy'
  )
  return requireServerSuccess(response.data).data
}
export async function savePolicyConfig(options: Record<string, string>) {
  const response = await api.patch<Response<PolicyConfig>>(
    '/api/option/request_policy',
    { options }
  )
  return requireServerSuccess(response.data).data
}
