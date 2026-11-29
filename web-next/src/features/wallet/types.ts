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
// ============================================================================
// Wallet Type Definitions
// ============================================================================

/**
 * Generic API response
 */
export interface ApiResponse<T = unknown> {
  success?: boolean
  message?: string
  data?: T
}

/**
 * Standard API response types
 */
export type TopupInfoResponse = ApiResponse<TopupInfo>
export type RedemptionResponse = ApiResponse<number>
export type AmountResponse = ApiResponse<string>
export type PaymentResponse = ApiResponse<Record<string, unknown>> & {
  url?: string
}

/** Payment launch metadata returned by `/api/user/pay`. */
export interface PaymentLaunchResult {
  mode?: 'redirect' | 'qrcode'
  trade_no?: string
  qr_code?: string
  expires_in?: number
}
export type AffiliateCodeResponse = ApiResponse<string>
export type AffiliateTransferResponse = ApiResponse

/** 领取页可领取的兑换码（不含 key，领取按 id 走）。 */
export interface ClaimableRedemption {
  id: number
  name: string
  remark: string
  quota: number
  remaining: number
  expired_time: number
  exclusive: boolean
}

export type ClaimableRedemptionsResponse = ApiResponse<{
  items: ClaimableRedemption[]
}>

/** 领取前的一次性人机校验挑战。 */
export interface RedemptionChallenge {
  enabled: boolean
  challenge_id?: string
  challenge?: string
  bits?: number
  expires_in?: number
}

/**
 * Payment method configuration
 */
export interface PaymentMethod {
  /** Display name of payment method */
  name: string
  /** Payment method type identifier */
  type: string
  /** Legacy optional color for UI display */
  color?: string
  /** Minimum topup amount for this payment method */
  min_topup?: number
  /** Optional react-icons component name or safe icon URL */
  icon?: string
  /** Gateway behind this method: `epay` (default) or `alipay`. */
  provider?: string
  /** Alipay only: `page`, `wap` or `qr`. Blank picks page/wap from the device. */
  mode?: string
}

/** Order handed to the wallet after an Alipay QR code was created. */
export interface AlipayQrPayment {
  tradeNo: string
  qrCode: string
  expiresIn: number
}

/**
 * Topup configuration information
 */
export interface TopupInfo {
  /** Whether online topup is enabled */
  enable_online_topup: boolean
  /** Available payment methods */
  pay_methods: PaymentMethod[]
  /** Minimum topup amount for online topup */
  min_topup: number
  /** Preset amount options */
  amount_options: number[]
  /** Discount rates by amount */
  discount: Record<number, number>
  /** Optional topup link for purchasing codes */
  topup_link?: string
  /** Whether redemption code usage is enabled */
  enable_redemption?: boolean
}

/**
 * Preset amount option with optional discount
 */
export interface PresetAmount {
  /** Preset amount value */
  value: number
  /** Optional discount rate (0-1) */
  discount?: number
}

/**
 * Redemption code request
 */
export interface RedemptionRequest {
  /** Redemption code key */
  key: string
}

/**
 * Payment request parameters
 */
export interface PaymentRequest {
  /** Topup amount */
  amount: number
  /** Payment method identifier */
  payment_method: string
}

/**
 * Amount calculation request
 */
export interface AmountRequest {
  /** Topup amount to calculate */
  amount: number
}

/**
 * Affiliate quota transfer request
 */
export interface AffiliateTransferRequest {
  /** Quota amount to transfer */
  quota: number
}

/**
 * User wallet data
 */
export interface UserWalletData {
  /** User ID */
  id: number
  /** Username */
  username: string
  /** Current quota balance */
  quota: number
  /** Total used quota */
  used_quota: number
  /** Total request count */
  request_count: number
  /** Affiliate quota (pending rewards) */
  aff_quota: number
  /** Total affiliate quota earned (historical) */
  aff_history_quota: number
  /** Number of successful affiliate invites */
  aff_count: number
  /** User group */
  group: string
}

/**
 * Current-period claim status for the single quota pool
 */
export interface QuotaPoolClaimStatus {
  pool_period_key: string
  user_period_key: string
  global_granted: number
  user_granted: number
  user_count: number
  global_cap_reached: boolean
  user_cap_reached: boolean
  count_limit_reached: boolean
  time_open: boolean
  balance_allowed: boolean
  checked_in_today: boolean
  total_claims: number
  total_quota: number
  // 连续签到与倍率：current_rate 是下一次领取实际生效的倍率。
  streak_days: number
  current_rate: number
  next_tier_days: number
  next_tier_rate: number
  // 补签：makeup_target_date 是唯一可补的那一天。
  makeup_cards: number
  makeup_available: boolean
  makeup_target_date: string
}

/**
 * Quota pool config + status response
 */
export interface QuotaPoolStatusResponse {
  enabled: boolean
  pool_period: string
  user_period: string
  amount_type: 'fixed' | 'random'
  amount: number
  min_amount: number
  max_amount: number
  pool_period_cap: number
  user_period_cap: number
  user_period_count_limit: number
  time_rule: string
  balance_mode: 'off' | 'below' | 'above'
  balance_limit: number
  status: QuotaPoolClaimStatus
}

/**
 * Per-day aggregated claim/check-in record
 */
export interface QuotaClaimDayRecord {
  date: string
  count: number
  quota: number
  checkin_count: number
  /** 当天被补签补上的条数（补签记在 for_date 那天，不算领取）。 */
  makeup_count?: number
}

/**
 * Monthly per-day records response
 */
export interface QuotaPoolRecordsResponse {
  month: string
  records: QuotaClaimDayRecord[]
}

/**
 * Topup record status
 */
export type TopupStatus = 'success' | 'pending' | 'expired'

/**
 * Topup billing record (充值记录 + 订阅订单合并视图)
 */
export interface TopupRecord {
  /** Record ID */
  id: number
  /** User ID */
  user_id: number
  /** Order type: 充值记录 / 订阅订单 */
  type: 'topup' | 'subscription'
  /** Order kind for subscription rows: 订阅订单 / 固定分组商品订单 */
  kind?: 'subscription' | 'group_pin'
  /** Topup amount (quota); subscription orders omit this */
  amount?: number
  /** Plan id for subscription orders */
  plan_id?: number
  /** Pin product id for group_pin orders */
  pin_product_id?: number
  /** Plan title snapshot for subscription orders（固定分组订单为商品标题） */
  plan_title?: string
  /** Payment amount (actual money paid) */
  money: number
  /** Trade/order number */
  trade_no: string
  /** Payment method type */
  payment_method: string
  /** Creation timestamp */
  create_time: number
  /** Completion timestamp */
  complete_time?: number
  /** Payment status */
  status: TopupStatus
}

/**
 * Billing history response
 */
export interface BillingHistoryResponse {
  items: TopupRecord[]
  total: number
}

/**
 * Complete order request (admin only)
 */
export interface CompleteOrderRequest {
  trade_no: string
}
