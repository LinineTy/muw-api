// @muw-owned

/**
 * 「专属 API 地址」提示的确认状态。
 *
 * 两个维度都要记：
 * 1. **按账号分开**（`api_address_ack:<用户 id>`）：同一台浏览器换号登录时，
 *    别人确认过的状态不该替当前账号做主；
 * 2. 记的是**已经确认过的地址本身**（多条地址用换行拼起来），不是一个布尔值：
 *    地址换了（母域调整、前缀重置）记录自然对不上，提示会再弹一次。
 */
const ACK_PREFIX = 'api_address_ack:'
/** 早期版本用的全局单键，读到就地清掉，避免与新键混淆。 */
const LEGACY_ACK_KEY = 'api_address_ack'

export function addressFingerprint(urls: string[]): string {
  // 排序 + 转小写再比较：母域列表的顺序、大小写不该让「已确认」失效，
  // 否则同一组地址会在两次加载里算出不同指纹，弹窗看起来像随机出现。
  return [...urls]
    .map((url) => url.trim().toLowerCase())
    .sort()
    .join('\n')
}

function storageKey(scope: string): string {
  return `${ACK_PREFIX}${scope}`
}

export function readAckedAddress(scope: string): string | null {
  if (typeof window === 'undefined' || !scope) return null
  try {
    window.localStorage.removeItem(LEGACY_ACK_KEY)
    return window.localStorage.getItem(storageKey(scope))
  } catch {
    return null
  }
}

export function ackAddress(scope: string, fingerprint: string): void {
  if (typeof window === 'undefined' || !scope) return
  try {
    window.localStorage.removeItem(LEGACY_ACK_KEY)
    window.localStorage.setItem(storageKey(scope), fingerprint)
  } catch {
    // 隐私模式写不进去：下次进来再提示一次，不算故障。
  }
}
