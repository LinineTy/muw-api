// @muw-owned

/**
 * 把 User-Agent 归并成「客户端 · 平台」两段，供表格一列展示。
 *
 * 原始 UA 一百多字符，直接塞进表格会把列宽撑爆；同一个客户端的写法在不同版本里也
 * 不统一（claude-cli 与 claude-code、OpenAI/Python 与 openai-python），所以这里按
 * 「家族」归并：先命中具体工具/SDK，再退到浏览器，最后才回落原串。
 *
 * 规则自上而下匹配，先写更具体的：Cursor、Windsurf 这类 Electron 客户端的 UA 里同样
 * 带 Chrome，必须排在浏览器之前；Edg/OPR 之于 Chrome 同理。版本号只留主版本。
 */
type ClientRule = {
  pattern: RegExp
  /** 同一家族的不同写法指向同一个展示名 */
  name: string
  /** 是否带主版本号：工具与浏览器带，部分 SDK 只留名字 */
  majorVersion?: boolean
}

const CLIENT_RULES: ClientRule[] = [
  // ---- 终端 / 编辑器里的编码 Agent ----
  { pattern: /claude-cli\/(\d[\d.]*)/i, name: 'Claude Code', majorVersion: true },
  { pattern: /claude-code\/(\d[\d.]*)/i, name: 'Claude Code', majorVersion: true },
  { pattern: /codex-cli\/(\d[\d.]*)/i, name: 'Codex CLI', majorVersion: true },
  { pattern: /gemini-cli\/(\d[\d.]*)/i, name: 'Gemini CLI', majorVersion: true },
  { pattern: /qwen-code\/(\d[\d.]*)/i, name: 'Qwen Code', majorVersion: true },
  { pattern: /opencode\/(\d[\d.]*)/i, name: 'OpenCode', majorVersion: true },
  { pattern: /aider\/(\d[\d.]*)/i, name: 'Aider', majorVersion: true },
  { pattern: /roo[- ]?code\/(\d[\d.]*)/i, name: 'Roo Code', majorVersion: true },
  { pattern: /cline\/(\d[\d.]*)/i, name: 'Cline', majorVersion: true },
  { pattern: /continue\/(\d[\d.]*)/i, name: 'Continue', majorVersion: true },
  { pattern: /cursor\/(\d[\d.]*)/i, name: 'Cursor', majorVersion: true },
  { pattern: /windsurf\/(\d[\d.]*)/i, name: 'Windsurf', majorVersion: true },
  { pattern: /zed\/(\d[\d.]*)/i, name: 'Zed', majorVersion: true },
  { pattern: /jetbrains|intellij|pycharm|goland|webstorm/i, name: 'JetBrains' },
  // ---- 桌面与自建 Web 客户端 ----
  { pattern: /cherrystudio\/(\d[\d.]*)/i, name: 'Cherry Studio', majorVersion: true },
  { pattern: /chatbox\/(\d[\d.]*)/i, name: 'Chatbox', majorVersion: true },
  { pattern: /chatgpt-next-web|nextchat/i, name: 'NextChat' },
  { pattern: /lobe-?chat/i, name: 'LobeChat' },
  { pattern: /open-?webui/i, name: 'Open WebUI' },
  { pattern: /dify[\/ ]/i, name: 'Dify' },
  { pattern: /n8n[\/ ]/i, name: 'n8n' },
  { pattern: /litellm/i, name: 'LiteLLM' },
  { pattern: /langchain/i, name: 'LangChain' },
  { pattern: /llama[-_]?index/i, name: 'LlamaIndex' },
  // ---- 各家 SDK ----
  { pattern: /OpenAI\/Python[ \/](\d[\d.]*)/i, name: 'OpenAI Python', majorVersion: true },
  { pattern: /OpenAI\/NodeJS\/(\d[\d.]*)/i, name: 'OpenAI Node', majorVersion: true },
  { pattern: /openai-python\/(\d[\d.]*)/i, name: 'OpenAI Python', majorVersion: true },
  { pattern: /openai-node\/(\d[\d.]*)/i, name: 'OpenAI Node', majorVersion: true },
  { pattern: /Anthropic\/Python[ \/](\d[\d.]*)/i, name: 'Anthropic Python', majorVersion: true },
  { pattern: /Anthropic\/NodeJS[ \/](\d[\d.]*)/i, name: 'Anthropic Node', majorVersion: true },
  { pattern: /google-genai-sdk\/(\d[\d.]*)/i, name: 'Google GenAI', majorVersion: true },
  { pattern: /google-generativeai\/(\d[\d.]*)/i, name: 'Google GenAI', majorVersion: true },
  // ---- 脚本与 HTTP 客户端 ----
  { pattern: /curl\/(\d[\d.]*)/i, name: 'curl', majorVersion: true },
  { pattern: /wget\/(\d[\d.]*)/i, name: 'Wget', majorVersion: true },
  { pattern: /httpie\/(\d[\d.]*)/i, name: 'HTTPie', majorVersion: true },
  { pattern: /postmanruntime\/(\d[\d.]*)/i, name: 'Postman', majorVersion: true },
  { pattern: /insomnia\/(\d[\d.]*)/i, name: 'Insomnia', majorVersion: true },
  { pattern: /python-requests\/(\d[\d.]*)/i, name: 'python-requests', majorVersion: true },
  { pattern: /python-httpx\/(\d[\d.]*)/i, name: 'httpx', majorVersion: true },
  { pattern: /httpx\/(\d[\d.]*)/i, name: 'httpx', majorVersion: true },
  { pattern: /aiohttp\/(\d[\d.]*)/i, name: 'aiohttp', majorVersion: true },
  { pattern: /axios\/(\d[\d.]*)/i, name: 'axios', majorVersion: true },
  { pattern: /undici/i, name: 'undici' },
  { pattern: /node-fetch\/(\d[\d.]*)/i, name: 'node-fetch', majorVersion: true },
  { pattern: /okhttp\/(\d[\d.]*)/i, name: 'okhttp', majorVersion: true },
  { pattern: /go-http-client\/(\d[\d.]*)/i, name: 'Go http', majorVersion: true },
  { pattern: /java\/(\d[\d.]*)/i, name: 'Java', majorVersion: true },
  { pattern: /dart\/(\d[\d.]*)/i, name: 'Dart', majorVersion: true },
  { pattern: /bun\/(\d[\d.]*)/i, name: 'Bun', majorVersion: true },
  { pattern: /deno\/(\d[\d.]*)/i, name: 'Deno', majorVersion: true },
  { pattern: /node\/?v?(\d[\d.]*)/i, name: 'Node', majorVersion: true },
  // ---- 浏览器（必须最后：Electron 客户端里也带 Chrome/Safari）----
  { pattern: /Edg\/(\d[\d.]*)/i, name: 'Edge', majorVersion: true },
  { pattern: /OPR\/(\d[\d.]*)/i, name: 'Opera', majorVersion: true },
  { pattern: /Firefox\/(\d[\d.]*)/i, name: 'Firefox', majorVersion: true },
  { pattern: /Chrome\/(\d[\d.]*)/i, name: 'Chrome', majorVersion: true },
  { pattern: /Version\/(\d[\d.]*).*Safari/i, name: 'Safari', majorVersion: true },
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
  for (const rule of CLIENT_RULES) {
    const match = ua.match(rule.pattern)
    if (!match) continue
    // 版本号只留主版本：1.2.3 这种第三位对排查没帮助。0.x 的客户端只写名字——
    // 「Cursor 0」「Cline 0」这种主版本没有信息量。
    const major = (match[1] ?? '').split('.')[0]
    const showVersion = rule.majorVersion === true && major !== '' && major !== '0'
    client = showVersion ? `${rule.name} ${major}` : rule.name
    break
  }

  const platform = PLATFORMS.find(([pattern]) => pattern.test(ua))?.[1] ?? ''

  const summary = [client, platform].filter(Boolean).join(' · ')
  if (summary) return summary
  return ua.length > 40 ? `${ua.slice(0, 40)}…` : ua
}
