// @muw-owned

/**
 * 把 User-Agent 归并成「客户端 · 平台」两段，供表格一列展示。
 *
 * 原始 UA 一百多字符，直接塞进表格会把列宽撑爆；同一个客户端的写法在不同版本里也
 * 不统一（claude-cli 与 claude-code、OpenAI/Python 与 openai-python），所以这里按
 * 「家族」归并：先命中具体工具/SDK，再退到浏览器，最后才回落到平台。
 *
 * 名字后面不拼版本号：`claude-cli/2.1.149` 显示成「Claude Code 2」这种半截数字既
 * 看不懂也占地方，原始 UA 本来就在悬停提示与详情里可查。
 *
 * 规则自上而下匹配，先写更具体的：Cursor、Windsurf 这类 Electron 客户端的 UA 里同样
 * 带 Chrome，必须排在浏览器之前；Edg/OPR 之于 Chrome 同理。
 */
type ClientRule = {
  pattern: RegExp
  /** 同一家族的不同写法指向同一个展示名 */
  name: string
}

const CLIENT_RULES: ClientRule[] = [
  // ---- 终端 / 编辑器里的编码 Agent ----
  { pattern: /claude-cli|claude-code/i, name: 'Claude Code' },
  // Codex CLI 的交互界面（TUI）发的是 codex-tui，与 codex-cli 是同一个工具
  { pattern: /codex[-_](cli|tui)/i, name: 'Codex CLI' },
  // Codex 桌面端发的是 `Codex Desktop/<版本>`（也见 codex_desktop），名字带空格，
  // 首段兜底的正则不吃空格，必须单列规则
  { pattern: /codex[\s_-]*desktop/i, name: 'Codex Desktop' },
  { pattern: /gemini-cli/i, name: 'Gemini CLI' },
  { pattern: /qwen-code/i, name: 'Qwen Code' },
  { pattern: /opencode/i, name: 'OpenCode' },
  { pattern: /deepseek-harness|dsh-profile/i, name: 'DeepSeek Harness' },
  { pattern: /zcode/i, name: 'ZCode' },
  { pattern: /minis\//i, name: 'Minis' },
  // pi 的 UA 里同时带 node/v22，必须排在 Node 规则之前
  { pattern: /\bpi\/\d/i, name: 'Pi' },
  { pattern: /kivio/i, name: 'Kivio' },
  { pattern: /aider/i, name: 'Aider' },
  { pattern: /roo[- ]?code/i, name: 'Roo Code' },
  { pattern: /cline/i, name: 'Cline' },
  { pattern: /continue/i, name: 'Continue' },
  { pattern: /cursor/i, name: 'Cursor' },
  { pattern: /windsurf/i, name: 'Windsurf' },
  { pattern: /zed\//i, name: 'Zed' },
  { pattern: /jetbrains|intellij|pycharm|goland|webstorm/i, name: 'JetBrains' },
  // ---- 桌面与自建 Web 客户端 ----
  { pattern: /rikkahub/i, name: 'RikkaHub' },
  { pattern: /workbuddy/i, name: 'WorkBuddy' },
  { pattern: /easydict/i, name: 'Easydict' },
  // 欧路词典的 UA 以 /eusoft_eudic_... 开头，没有产品名段
  { pattern: /eudic|eusoft/i, name: 'Eudic' },
  { pattern: /pixpin/i, name: 'PixPin' },
  { pattern: /cherrystudio/i, name: 'Cherry Studio' },
  { pattern: /chatbox/i, name: 'Chatbox' },
  { pattern: /chatgpt-next-web|nextchat/i, name: 'NextChat' },
  { pattern: /lobe-?chat/i, name: 'LobeChat' },
  { pattern: /open-?webui/i, name: 'Open WebUI' },
  // Flutter 聊天客户端，UA 里同时带 Dart，必须排在 Dart 规则之前
  { pattern: /kelivo/i, name: 'Kelivo' },
  { pattern: /dify[/ ]/i, name: 'Dify' },
  { pattern: /n8n[/ ]/i, name: 'n8n' },
  { pattern: /litellm/i, name: 'LiteLLM' },
  { pattern: /langchain/i, name: 'LangChain' },
  { pattern: /llama[-_]?index/i, name: 'LlamaIndex' },
  // ---- 各家 SDK ----
  { pattern: /OpenAI\/Python|openai-python/i, name: 'OpenAI Python' },
  { pattern: /OpenAI\/NodeJS|openai-node/i, name: 'OpenAI Node' },
  { pattern: /Anthropic\/Python|anthropic-python/i, name: 'Anthropic Python' },
  { pattern: /Anthropic\/NodeJS|anthropic-node/i, name: 'Anthropic Node' },
  { pattern: /google-genai-sdk|google-generativeai/i, name: 'Google GenAI' },
  // Vercel AI SDK 的默认 UA（ai/6.x 与 ai-sdk/...）里也带 node.js/24，必须排在 Node 之前
  { pattern: /ai-sdk\/|^ai\/\d/i, name: 'AI SDK' },
  // ---- 脚本与 HTTP 客户端 ----
  { pattern: /curl\//i, name: 'curl' },
  { pattern: /wget\//i, name: 'Wget' },
  { pattern: /httpie\//i, name: 'HTTPie' },
  { pattern: /postmanruntime/i, name: 'Postman' },
  { pattern: /insomnia/i, name: 'Insomnia' },
  { pattern: /python-requests/i, name: 'python-requests' },
  { pattern: /python-httpx|httpx\//i, name: 'httpx' },
  { pattern: /aiohttp/i, name: 'aiohttp' },
  { pattern: /axios/i, name: 'axios' },
  { pattern: /undici/i, name: 'undici' },
  { pattern: /node-fetch/i, name: 'node-fetch' },
  { pattern: /okhttp/i, name: 'okhttp' },
  { pattern: /go-http-client/i, name: 'Go http' },
  { pattern: /dalvik/i, name: 'Android App' },
  { pattern: /java\//i, name: 'Java' },
  { pattern: /dart\//i, name: 'Dart' },
  { pattern: /bun\//i, name: 'Bun' },
  { pattern: /deno\//i, name: 'Deno' },
  { pattern: /node\/?v?\d/i, name: 'Node' },
  { pattern: /^node\b/i, name: 'Node' },
  // ---- 浏览器（必须最后：Electron 客户端里也带 Chrome/Safari）----
  { pattern: /Edg\//i, name: 'Edge' },
  { pattern: /OPR\//i, name: 'Opera' },
  { pattern: /Firefox\//i, name: 'Firefox' },
  { pattern: /Chrome\//i, name: 'Chrome' },
  { pattern: /Safari\//i, name: 'Safari' },
]

const PLATFORMS: Array<[RegExp, string]> = [
  // Codex 桌面端等原生客户端写「Windows 10.0.26100」，不带 NT 段；
  // 只认「Windows 数字」，否则 WSL 里 WindowsTerminal 会把 Ubuntu 判成 Windows
  [/Windows NT|Windows \d/, 'Windows'],
  [/iPhone|iPad|iPod/, 'iOS'],
  [/Android/, 'Android'],
  // 原生客户端（Codex 桌面端等）写「Mac OS 15.3.2」，不带 X 段
  [/Macintosh|Mac OS X|Mac OS \d/, 'macOS'],
  [/CrOS/, 'ChromeOS'],
  [/Linux/, 'Linux'],
]

/**
 * 认不出来的客户端：取开头 `名字/版本` 里那段名字。
 *
 * 新工具层出不穷，规则表一周不更新就会有一批 UA 落进「未知」；这里用首段兜底，
 * 名字不做美化（ZCode 就显示 ZCode），下次真要改文案再补规则。
 *
 * 两种不猜：浏览器系以 Mozilla/5.0 开头（真正的名字在后面的 token 里，由规则负责），
 * 以及首段是通用运行时（node、python 这类，写了也没有信息量）。
 */
const FALLBACK_DENY = new Set([
  'mozilla',
  'applewebkit',
  'gecko',
  'compatible',
  'ai',
  'ai-sdk',
  'node',
  'python',
  'java',
  'darwin',
  'cfnetwork',
])

function fallbackClientName(ua: string): string {
  if (/^mozilla\/5\.0/i.test(ua)) return ''
  const match = /^([A-Za-z][A-Za-z0-9._-]{1,40})\//.exec(ua)
  if (!match) return ''
  return FALLBACK_DENY.has(match[1].toLowerCase()) ? '' : match[1]
}

export function describeUserAgent(raw: string | undefined | null): string {
  const ua = (raw ?? '').trim()
  if (!ua) return ''

  const client =
    CLIENT_RULES.find((rule) => rule.pattern.test(ua))?.name ??
    fallbackClientName(ua)
  const platform = PLATFORMS.find(([pattern]) => pattern.test(ua))?.[1] ?? ''

  // 「Android App · Android」这种重复平台直接省掉后半段。
  const parts = [client]
  if (platform && !client.toLowerCase().includes(platform.toLowerCase())) {
    parts.push(platform)
  }
  return parts.filter(Boolean).join(' · ')
}
