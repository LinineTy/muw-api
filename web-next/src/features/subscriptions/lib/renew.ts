// @muw-owned
import type { SubscriptionPlan } from '../types'
import { planDurationSeconds } from './format'

/**
 * 续费能力的唯一前端判据（与后端的续费门一一对应）：
 * - `allow_renew === false`：管理员停了这个套餐的续费，手动续费、epay 下单、自动续费全部拒绝；
 * - 有效期 <= 24 小时：后端硬规则，只禁自动续费（手动续费照常），因为这类套餐一创建就会
 *   落在「24 小时内到期」的续费窗口里，开了开关就等于无限续期。
 *
 * 返回 null 表示两条都不占，可以续费、也可以开自动续费。
 */
export type RenewBlocker = 'stopped' | 'shortAutoRenew' | null

export function renewBlocker(
  plan?: Partial<SubscriptionPlan> | null
): RenewBlocker {
  if (!plan) return null
  if (plan.allow_renew === false) return 'stopped'
  const seconds = planDurationSeconds(plan)
  if (seconds > 0 && seconds <= 86400) return 'shortAutoRenew'
  return null
}
