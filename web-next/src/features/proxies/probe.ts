// @muw-owned
import type { ProxyProbeResult } from './types'

/** 探测方式的可选项：'' / both 是同一档（都跑）。 */
export const PROBE_METHOD_OPTIONS = [
  { value: 'both', label: 'Both tiers' },
  { value: 'tcp', label: 'TCP connect only' },
  { value: 'http', label: 'HTTP through the exit only' },
] as const

/** 常用靶子：点一下就追加一行（也可以自己填）。 */
export const COMMON_PROBE_SOURCES = [
  'https://cp.cloudflare.com/generate_204',
  'https://www.gstatic.com/generate_204',
  'https://www.microsoft.com/',
  'https://opencode.ai/inference',
] as const

/** 逐靶子结果存在 proxies.probe_results（后端写的 JSON 串），解析失败当没有。 */
export function parseProbeResults(raw: string): ProxyProbeResult[] {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? (parsed as ProxyProbeResult[]) : []
  } catch {
    return []
  }
}

/** 追加一条靶子到多行文本里（已存在就不重复加）。 */
export function appendProbeSource(raw: string, target: string): string {
  const lines = raw
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
  if (lines.includes(target)) return lines.join('\n')
  lines.push(target)
  return lines.join('\n')
}
