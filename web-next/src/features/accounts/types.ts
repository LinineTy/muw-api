/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

// 账户类型与渠道类型共用同一套厂商编号（channels.type / accounts.type 同源）。
import type { KeyStatus } from '@/features/channels/types'

export interface AccountChannelInfo {
  is_multi_key?: boolean
  multi_key_mode?: string
  multi_key_size?: number
  multi_key_polling_index?: number
}

export interface Account {
  id: number
  name: string
  type: number
  status: number
  key_masked: string
  openai_organization?: string | null
  base_url?: string | null
  other?: string
  setting?: string | null
  settings?: string
  balance: number
  balance_updated_time: number
  other_info?: string
  remark?: string | null
  created_time: number
  channel_info: AccountChannelInfo
  coding_plan_provider?: string | null
  coding_plan_key_masked?: string
  coding_plan_quota_group?: string
  coding_plan_auto_control?: boolean | null
  coding_plan_disable_threshold?: number | null
  coding_plan_enable_threshold?: number | null
  // 手动停用规则：两项都配且同时命中才停用该账户（额度/凭证是账户属性）
  disable_status_codes?: string | null
  disable_keywords?: string | null
  /** 连续命中次数阈值；1 = 首次命中即停（期间每成功一次都清零） */
  disable_rule_threshold?: number | null
  updated_at?: number
  auto_generated?: boolean
}

export interface AccountListItem {
  account: Account
  channel_count: number
  referenced: boolean
  /** 引用该账户的渠道摘要（列表页直接展示"被哪些渠道引用"） */
  channels?: AccountChannelRef[]
}

/** 编码套餐余量（与渠道侧同构，见 dto/coding_plan.go） */
export interface AccountCodingPlanTier {
  name: string
  utilization: number
  resets_at?: string | null
  /** 下面是窗口原始值（小数，单位随厂商：credits/次数），只有厂商返回时才有 */
  limit?: number
  remaining?: number
  used?: number
  /** 自有站：窗口时长，前端按语言渲染成「6 小时」 */
  window_unit?: string
  window_value?: number
  /** 自有站：上面三个数值是原始 quota 计数，展示前要按 QuotaPerUnit 折成金额 */
  quota_units?: boolean
  /** 自有站：封顶窗口（窗口长于剩余期，订阅内不重置，这一份就是总上限） */
  is_cap?: boolean
}

/** 窗口外的额外额度（如 Command Code 的额外购买/赠送 credits，不受窗口限制） */
export interface AccountCodingPlanExtra {
  purchased?: number
  free?: number
}

/** 一张额度重置卡（目前只有智谱 GLM Coding Plan 有）。 */
export interface AccountCodingPlanResetCard {
  /** 厂商侧的记录 id；用卡时原样带回 */
  id: string
  /** 发放渠道；不解释，只做透传 */
  grant_type?: string
  /** 过期时间（RFC3339） */
  expires_at: string
}

/** 额度重置卡持仓。厂商没这个概念（或查不到）时整个字段不返回。 */
export interface AccountCodingPlanResets {
  five_hour?: AccountCodingPlanResetCard[]
  week?: AccountCodingPlanResetCard[]
  last_five_hour_used_at?: string
  last_week_used_at?: string
}

export interface AccountCodingPlanQuota {
  success: boolean
  error?: string
  level?: string
  tiers: AccountCodingPlanTier[]
  /** 额外额度；厂商没这个概念或额度为 0 时不返回 */
  extra?: AccountCodingPlanExtra
  /** 额度重置卡持仓；厂商没这个概念时不返回 */
  resets?: AccountCodingPlanResets
  queried_at: number
}

/** 凭证探测结果（账户抽屉「授权」流程）：能不能查、这是谁的、什么时候过期。 */
export interface AccountCodingPlanProbe {
  success: boolean
  error?: string
  /** 规范化后的凭证；成功时应写回账户的套餐 key */
  credential?: string
  /** 账号标识（邮箱优先） */
  account?: string
  workspace_id?: string
  /** 会话型凭证的到期时间（RFC3339） */
  session_expires_at?: string
  level?: string
  quota?: AccountCodingPlanQuota
}

/**
 * 账户余额查询响应。上游不支持余额查询的账户类型（如 Zhipu GLM）后端回
 * HTTP 200 + `success:false`，此时**没有 data** —— 所以调用方必须先判 success，
 * 不能直接取 `data.balance`。
 */
export interface AccountBalanceResponse {
  success: boolean
  message?: string
  data?: { balance: number }
}

// 账户列表筛选下拉的计数（类型/状态分布 + 被引用数 + 监控数）
export interface AccountFacets {
  type: Record<string, number>
  status: Record<string, number>
  referenced: number
  monitoring: number
}

export interface GetAccountsResponse {
  items: AccountListItem[]
  total: number
  page: number
  page_size: number
  facets?: AccountFacets
}

export interface GetAccountResponse {
  success: boolean
  message?: string
  data: Account
}

export interface AccountChannelRef {
  id: number
  name: string
  status: number
  models: string
}

export interface CreateAccountRequest {
  name: string
  type: number
  key: string
  base_url?: string | null
  openai_organization?: string | null
  setting?: string | null
  other?: string
  coding_plan_provider?: string | null
  coding_plan_key?: string
  coding_plan_auto_control?: boolean | null
  coding_plan_disable_threshold?: number | null
  coding_plan_enable_threshold?: number | null
  // 手动停用规则：两项都配且同时命中才停用该账户（额度/凭证是账户属性）
  disable_status_codes?: string | null
  disable_keywords?: string | null
  /** 连续命中次数阈值；1 = 首次命中即停（期间每成功一次都清零） */
  disable_rule_threshold?: number | null
  remark?: string | null
  is_multi_key?: boolean
  multi_key_mode?: string
}

export interface UpdateAccountRequest {
  id: number
  name?: string
  type?: number
  key?: string
  base_url?: string | null
  openai_organization?: string | null
  setting?: string | null
  other?: string
  coding_plan_provider?: string | null
  coding_plan_key?: string
  coding_plan_auto_control?: boolean | null
  coding_plan_disable_threshold?: number | null
  coding_plan_enable_threshold?: number | null
  // 手动停用规则：两项都配且同时命中才停用该账户（额度/凭证是账户属性）
  disable_status_codes?: string | null
  disable_keywords?: string | null
  /** 连续命中次数阈值；1 = 首次命中即停（期间每成功一次都清零） */
  disable_rule_threshold?: number | null
  remark?: string | null
  status?: number
  multi_key_mode?: string
}

export const ACCOUNT_STATUS = {
  ENABLED: 1,
  MANUALLY_DISABLED: 2,
  AUTO_DISABLED: 3,
} as const

// ============================================================================
// 多密钥管理（账户抽屉）：复用渠道侧 multi_key/manage，account_id 直连账户
// ============================================================================

/** 密钥状态行与服务端同构，直接复用渠道侧类型（后端只有一份 KeyStatus） */
export type AccountMultiKeyKey = KeyStatus

export type AccountMultiKeyAction =
  | 'get_key_status'
  | 'add_key'
  | 'enable_key'
  | 'disable_key'
  | 'delete_key'

export interface AccountMultiKeyManageParams {
  account_id: number
  action: AccountMultiKeyAction
  key_index?: number
  /** add_key：待追加的密钥（一行一把，服务端按换行拆开并去掉已存在的） */
  keys?: string[]
  page?: number
  page_size?: number
  status?: number
}

export interface AccountMultiKeyActionResponse {
  success: boolean
  message?: string
  /** add_key 返回追加后的总把数（用于同步抽屉里的多密钥开关/计数） */
  data?: { total?: number }
}

export interface AccountMultiKeyStatusData {
  keys: AccountMultiKeyKey[]
  total: number
  page: number
  page_size: number
  total_pages: number
  enabled_count: number
  manual_disabled_count: number
  auto_disabled_count: number
}

export interface AccountMultiKeyStatusResponse extends AccountMultiKeyActionResponse {
  data?: AccountMultiKeyStatusData & AccountMultiKeyActionResponse['data']
}
