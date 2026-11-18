// @muw-owned

/**
 * 「专属 API 地址」提示的确认状态。
 *
 * 记的是**已经确认过的地址本身**（多条地址用换行拼起来），不是一个布尔值：
 * 地址换了（母域调整、前缀重置）记录自然对不上，提示会再弹一次。
 */
export const API_ADDRESS_ACK_KEY = 'api_address_ack'

export function addressFingerprint(urls: string[]): string {
  return urls.join('\n')
}

export function readAckedAddress(): string | null {
  if (typeof window === 'undefined') return null
  try {
    return window.localStorage.getItem(API_ADDRESS_ACK_KEY)
  } catch {
    return null
  }
}

export function ackAddress(fingerprint: string): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(API_ADDRESS_ACK_KEY, fingerprint)
  } catch {
    // 隐私模式写不进去：下次进来再提示一次，不算故障。
  }
}
