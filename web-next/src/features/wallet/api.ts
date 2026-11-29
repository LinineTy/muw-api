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
import { api } from '@/lib/api'

import type {
  RedemptionRequest,
  PaymentRequest,
  AmountRequest,
  AffiliateTransferRequest,
  ApiResponse,
  TopupInfoResponse,
  RedemptionResponse,
  AmountResponse,
  PaymentResponse,
  AffiliateCodeResponse,
  AffiliateTransferResponse,
  BillingHistoryResponse,
  CompleteOrderRequest,
  ClaimableRedemptionsResponse,
  RedemptionChallenge,
} from './types'

// ============================================================================
// Wallet API Functions
// ============================================================================

/**
 * Check if API response is successful
 */
export function isApiSuccess(response: ApiResponse): boolean {
  return response.success === true || response.message === 'success'
}

/**
 * Get topup configuration info
 */
export async function getTopupInfo(): Promise<TopupInfoResponse> {
  const res = await api.get('/api/user/topup/info')
  return res.data
}

/**
 * Redeem a topup code
 */
export async function redeemTopupCode(
  request: RedemptionRequest
): Promise<RedemptionResponse> {
  const res = await api.post('/api/user/topup', request)
  return res.data
}

/** 领取页：点名给我的专属码 + 已上架陈列的公开码。 */
export async function getClaimableRedemptions(): Promise<ClaimableRedemptionsResponse> {
  const res = await api.get('/api/user/redemptions/claimable')
  return res.data
}

/** 领取前领一份一次性人机校验挑战（校验关闭时 enabled=false）。 */
export async function getRedemptionChallenge(): Promise<
  ApiResponse<RedemptionChallenge>
> {
  const res = await api.post('/api/user/redemptions/challenge')
  return res.data
}

/** 按 id 领取一个兑换码；核销与手工输码同一条路径，不会重复发放。 */
export async function claimRedemption(
  id: number,
  body: { challenge_id?: string; nonce?: string }
): Promise<ApiResponse<number>> {
  const res = await api.post(`/api/user/redemptions/${id}/claim`, body)
  return res.data
}

/**
 * Calculate payment amount for regular payment
 */
export async function calculateAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post('/api/user/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Request regular payment
 */
export async function requestPayment(
  request: PaymentRequest
): Promise<PaymentResponse> {
  const res = await api.post('/api/user/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return {
    ...res.data,
    url: res.data.url || (res as unknown as { url?: string }).url,
  }
}

/**
 * Poll one of the current user's top-up orders (Alipay QR flow).
 */
export async function getTopUpStatus(
  tradeNo: string
): Promise<ApiResponse<{ trade_no: string; status: string }>> {
  const res = await api.get('/api/user/pay/status', {
    params: { trade_no: tradeNo },
  })
  return res.data
}

/**
 * Get affiliate code
 */
export async function getAffiliateCode(): Promise<AffiliateCodeResponse> {
  const res = await api.get('/api/user/aff')
  return res.data
}

/**
 * Transfer affiliate quota to balance
 */
export async function transferAffiliateQuota(
  request: AffiliateTransferRequest
): Promise<AffiliateTransferResponse> {
  const res = await api.post('/api/user/aff_transfer', request)
  return res.data
}

/**
 * Get billing history for current user (充值记录 + 订阅订单合并，可加 type 筛选)
 */
export async function getUserBillingHistory(
  page: number,
  pageSize: number,
  keyword?: string,
  status?: string,
  method?: string,
  type?: string
): Promise<ApiResponse<BillingHistoryResponse>> {
  const params = new URLSearchParams({
    p: page.toString(),
    page_size: pageSize.toString(),
  })
  if (keyword) {
    params.append('keyword', keyword)
  }
  if (status) {
    params.append('status', status)
  }
  if (method) {
    params.append('method', method)
  }
  if (type) {
    params.append('type', type)
  }
  const res = await api.get(`/api/user/topup/self?${params.toString()}`)
  return res.data
}

/**
 * Get billing history for all users (admin only)
 */
export async function getAllBillingHistory(
  page: number,
  pageSize: number,
  keyword?: string,
  status?: string,
  method?: string,
  type?: string
): Promise<ApiResponse<BillingHistoryResponse>> {
  const params = new URLSearchParams({
    p: page.toString(),
    page_size: pageSize.toString(),
  })
  if (keyword) {
    params.append('keyword', keyword)
  }
  if (status) {
    params.append('status', status)
  }
  if (method) {
    params.append('method', method)
  }
  if (type) {
    params.append('type', type)
  }
  const res = await api.get(`/api/user/topup?${params.toString()}`)
  return res.data
}

/**
 * Complete a pending order (admin only)
 */
export async function completeOrder(
  request: CompleteOrderRequest
): Promise<ApiResponse> {
  const res = await api.post('/api/user/topup/complete', request)
  return res.data
}

/**
 * 管理员补单订阅订单（epay 回调丢失/失败时人工完成并创建/续期订阅）。
 */
export async function completeSubscriptionOrder(
  tradeNo: string
): Promise<boolean> {
  const res = await api.post(
    '/api/subscription/admin/orders/complete',
    { trade_no: tradeNo },
    { skipErrorHandler: true } as Record<string, unknown>
  )
  return isApiSuccess(res.data)
}

/**
 * 管理员驳回/关闭待支付订阅订单（pending → expired）。
 */
export async function rejectSubscriptionOrder(
  tradeNo: string
): Promise<boolean> {
  const res = await api.post(
    '/api/subscription/admin/orders/reject',
    { trade_no: tradeNo },
    { skipErrorHandler: true } as Record<string, unknown>
  )
  return isApiSuccess(res.data)
}

/**
 * Get single quota pool config + current period claim status for the user
 */
export async function getQuotaPoolStatus(): Promise<ApiResponse> {
  const res = await api.get('/api/user/quota-pool')
  return res.data
}

/**
 * Get the user's per-day claim records for a month (calendar view)
 */
export async function getQuotaPoolRecords(month: string): Promise<ApiResponse> {
  const res = await api.get(
    `/api/user/quota-pool/records?month=${encodeURIComponent(month)}`
  )
  return res.data
}

/**
 * Claim quota from the quota pool
 */
export async function claimQuotaPool(): Promise<
  ApiResponse<{ quota: number; base_quota?: number; rate?: number }>
> {
  const res = await api.post('/api/user/quota-pool/claim')
  return res.data
}

/** 用一张补签卡补"连签起点前一天"。 */
export async function claimMakeup(): Promise<
  ApiResponse<{ for_date: string }>
> {
  const res = await api.post('/api/user/quota-pool/makeup')
  return res.data
}

/**
 * Check in (record a daily stamp without quota reward)
 */
export async function quotaCheckIn(): Promise<
  ApiResponse<{ checked_in_at: number }>
> {
  const res = await api.post('/api/user/quota-pool/checkin')
  return res.data
}
