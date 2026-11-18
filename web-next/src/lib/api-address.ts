// @muw-owned
import type { SystemStatus } from '@/features/auth/types'

/** 登录后 user 对象里与专属域相关的字段。 */
export type ApiAddressOwner =
  | {
      api_label?: string
      api_domains?: string[]
      api_domain?: string
    }
  | null
  | undefined

function ownerApiDomains(owner: ApiAddressOwner): string[] {
  const configured = owner?.api_domains?.length ? owner.api_domains : []
  const fallback = owner?.api_domain ? [owner.api_domain] : []
  return (configured.length > 0 ? configured : fallback).filter((domain) =>
    Boolean(domain?.trim())
  )
}

/**
 * 生成地址用的协议：跟随当前页面。
 * 生产是 https，内网/自签部署可能整站走 http —— 写死 https 会给出连不上的地址。
 */
export function addressScheme(): string {
  if (typeof window === 'undefined') return 'https'
  return window.location.protocol === 'http:' ? 'http' : 'https'
}

/** 账号自己的专属 API 地址（第一个母域为主地址）；没有前缀或母域时返回空数组。 */
export function personalApiUrls(owner: ApiAddressOwner): string[] {
  const label = owner?.api_label?.trim().toLowerCase()
  if (!label) return []
  const scheme = addressScheme()
  return ownerApiDomains(owner).map(
    (domain) => `${scheme}://${label}.${domain.trim()}`
  )
}

/** 站点启用的专属 API 母域（公开在 /api/status，前端据此判断是否已分域）。 */
export function siteApiDomains(status: SystemStatus | null): string[] {
  const raw = status?.api_domains ?? status?.data?.api_domains
  if (!Array.isArray(raw)) return []
  return raw.filter(
    (item): item is string => typeof item === 'string' && item.trim() !== ''
  )
}

/** 站点是否强制只走专属域（母域本身也拒绝模型调用）。 */
export function siteApiDomainEnforced(status: SystemStatus | null): boolean {
  const raw =
    status?.api_domain_enforce ??
    status?.data?.api_domain_enforce ??
    (status as { apiDomainEnforce?: unknown } | null)?.apiDomainEnforce
  return raw === true || raw === 'true'
}

/**
 * 母域本身就是可调用的地址：没开强制时任何账号的密钥都能直接在母域用。
 * 面板域不在此列：配置母域后它无条件 403，列出来只会给一个用不了的地址。
 */
export function publicApiUrls(status: SystemStatus | null): string[] {
  if (siteApiDomainEnforced(status)) return []
  const scheme = addressScheme()
  return siteApiDomains(status).map((domain) => `${scheme}://${domain.trim()}`)
}

/** 站点地址（面板域）：只用于站点链接，不能当 /v1 的基址。 */
export function siteAddress(status: SystemStatus | null): string {
  const candidates = [
    status?.server_address,
    status?.serverAddress,
    status?.data?.server_address,
    status?.data?.serverAddress,
  ]
  for (const candidate of candidates) {
    if (typeof candidate === 'string' && candidate.trim()) {
      return candidate.trim().replace(/\/+$/, '')
    }
  }
  return ''
}

/**
 * 调模型要用的 API 基址：专属域优先。
 * 站点已启用分域但账号没有前缀时返回空串 —— 宁可不出地址，也不给会被拒的面板域。
 * 未启用分域时回落到站点地址，兼容不分域的部署。
 */
export function resolveApiBaseUrl(
  owner: ApiAddressOwner,
  status: SystemStatus | null
): string {
  const personal = personalApiUrls(owner)[0]
  if (personal) return personal
  // 没有前缀时母域还能用（未开强制），它就是唯一可写的地址。
  const shared = publicApiUrls(status)[0]
  if (shared) return shared
  if (siteApiDomains(status).length > 0) return ''
  const site = siteAddress(status)
  if (site) return site
  return typeof window === 'undefined' ? '' : window.location.origin
}
