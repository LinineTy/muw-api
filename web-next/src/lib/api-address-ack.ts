// @muw-owned

/**
 * 「专属 API 地址」提示的确认状态。
 *
 * 记两件事：按账号分开（换号登录互不影响）、记的是见过的地址本身（地址变了要重提）。
 *
 * 确认后**不是永久消失**：没勾「不再提示」时只静默一天 —— 用户手快直接点掉，
 * 第二天打开还能再看到一次；勾了才永久记住。地址真的变了（母域调整、前缀重置）
 * 会立刻重新提示。
 */
const ACK_PREFIX = 'api_address_ack:'
/** 早期版本用的全局单键，读到就地清掉，避免与新键混淆。 */
const LEGACY_ACK_KEY = 'api_address_ack'
/** 没勾「不再提示」时的静默期：一天内不再打扰。 */
export const ACK_SNOOZE_SECONDS = 24 * 60 * 60

export type AddressAck = {
  fingerprint: string
  ackedAt: number
  permanent: boolean
}

/**
 * 指纹：排序 + 转小写再比较。母域列表顺序、大小写不该让「已确认」失效，
 * 否则同一组地址在两次加载里算出不同指纹，提示看起来像随机出现。
 */
export function addressFingerprint(urls: string[]): string {
  return [...urls]
    .map((url) => url.trim().toLowerCase())
    .sort()
    .join('\n')
}

function storageKey(scope: string): string {
  return `${ACK_PREFIX}${scope}`
}

function nowSeconds(): number {
  return Math.floor(Date.now() / 1000)
}

export function readAddressAck(scope: string): AddressAck | null {
  if (typeof window === 'undefined' || !scope) return null
  try {
    window.localStorage.removeItem(LEGACY_ACK_KEY)
    const raw = window.localStorage.getItem(storageKey(scope))
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<AddressAck>
    if (typeof parsed?.fingerprint !== 'string') return null
    return {
      fingerprint: parsed.fingerprint,
      ackedAt: typeof parsed.ackedAt === 'number' ? parsed.ackedAt : 0,
      permanent: parsed.permanent === true,
    }
  } catch {
    // 隐私模式 / 旧格式：当作没确认过，下次进来再提示一次。
    return null
  }
}

/**
 * 记下这次确认。permanent=true 表示勾了「不再提示」，否则只静默 30 天。
 */
export function ackAddress(
  scope: string,
  fingerprint: string,
  permanent: boolean,
  now: number = nowSeconds()
): void {
  if (typeof window === 'undefined' || !scope) return
  try {
    window.localStorage.removeItem(LEGACY_ACK_KEY)
    const record: AddressAck = { fingerprint, ackedAt: now, permanent }
    window.localStorage.setItem(storageKey(scope), JSON.stringify(record))
  } catch {
    // 写不进去就下次再提示，不算故障。
  }
}

/** 这次打开应用要不要弹：没确认过、地址变了，或静默期已过。 */
export function shouldShowAddressNotice(
  scope: string,
  fingerprint: string,
  now: number = nowSeconds()
): boolean {
  const ack = readAddressAck(scope)
  if (!ack) return true
  if (ack.fingerprint !== fingerprint) return true
  if (ack.permanent) return false
  return now - ack.ackedAt >= ACK_SNOOZE_SECONDS
}
