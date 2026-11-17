// @muw-owned

/**
 * 把 User-Agent 压成「浏览器 · 平台」两段，供表格一列展示。
 *
 * 原始 UA 一百多字符，直接塞进表格会把列宽撑爆；这里只留认得出来的两段，
 * 认不出来的（脚本、SDK、奇怪客户端）退回原串前 40 个字符。完整 UA 在详情里看。
 */
const BROWSERS: Array<[RegExp, string]> = [
  [/Edg\/(\d+)/, 'Edge'],
  [/OPR\/(\d+)/, 'Opera'],
  [/Chrome\/(\d+)/, 'Chrome'],
  [/Firefox\/(\d+)/, 'Firefox'],
  [/Version\/(\d+).*Safari/, 'Safari'],
  [/curl\/([\d.]+)/, 'curl'],
  [/python-requests\/([\d.]+)/, 'python-requests'],
  [/python-httpx\/([\d.]+)/, 'httpx'],
  [/okhttp\/([\d.]+)/, 'okhttp'],
  [/axios\/([\d.]+)/, 'axios'],
  [/node\/?v?([\d.]+)/, 'Node'],
  [/PostmanRuntime\/([\d.]+)/, 'Postman'],
  [/openai-python\/([\d.]+)/, 'openai-python'],
  [/openai-node\/([\d.]+)/, 'openai-node'],
]

const PLATFORMS: Array<[RegExp, string]> = [
  [/Windows NT/, 'Windows'],
  [/iPhone|iPad|iPod/, 'iOS'],
  [/Android/, 'Android'],
  [/Macintosh|Mac OS X/, 'macOS'],
  [/CrOS/, 'ChromeOS'],
  [/Linux/, 'Linux'],
]

export function describeUserAgent(raw: string | undefined | null): string {
  const ua = (raw ?? '').trim()
  if (!ua) return ''

  let client = ''
  for (const [pattern, name] of BROWSERS) {
    const match = ua.match(pattern)
    if (match) {
      // 版本号只留主版本：1.2.3 这种第三位对排查没帮助。
      const major = (match[1] ?? '').split('.')[0]
      client = major ? `${name} ${major}` : name
      break
    }
  }

  const platform = PLATFORMS.find(([pattern]) => pattern.test(ua))?.[1] ?? ''

  const summary = [client, platform].filter(Boolean).join(' · ')
  if (summary) return summary
  return ua.length > 40 ? `${ua.slice(0, 40)}…` : ua
}
