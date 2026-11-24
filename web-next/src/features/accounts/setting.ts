/**
 * 账户 setting 是一段自由 JSON（服务端只认 key，不认结构）。
 * 所有读写都走"只动自己的键、其余原样带回"，避免保存时把别的配置抹掉。
 */

function parseSetting(
  setting: string | null | undefined
): Record<string, unknown> {
  if (!setting) return {}
  try {
    const value: unknown = JSON.parse(setting)
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      return value as Record<string, unknown>
    }
  } catch {
    /* 非法 JSON 当空对象处理，别覆盖用户已存的内容 */
  }
  return {}
}

function stringify(parsed: Record<string, unknown>): string {
  return Object.keys(parsed).length === 0 ? '' : JSON.stringify(parsed)
}

/** 读取一个字符串字段（不存在或类型不对都返回空串）。 */
function readString(parsed: Record<string, unknown>, key: string): string {
  const value = parsed[key]
  return typeof value === 'string' ? value : ''
}

/** 写一个字符串字段；传空串等于删掉这个键。 */
function writeString(
  parsed: Record<string, unknown>,
  key: string,
  value: string
): string {
  const trimmed = value.trim()
  if (trimmed === '') {
    delete parsed[key]
  } else {
    parsed[key] = trimmed
  }
  return stringify(parsed)
}

/** 读取一个数字字段，返回给输入框用的字符串（无值返回空串）。 */
function readNumber(parsed: Record<string, unknown>, key: string): string {
  const value = parsed[key]
  if (typeof value === 'number' && Number.isFinite(value)) return String(value)
  if (typeof value === 'string' && value.trim() !== '') return value.trim()
  return ''
}

/** 写一个数字字段；传空串等于删掉这个键。 */
function writeNumber(
  parsed: Record<string, unknown>,
  key: string,
  value: string
): string {
  const trimmed = value.trim()
  const num = Number(trimmed)
  if (trimmed === '' || !Number.isFinite(num) || num <= 0) {
    delete parsed[key]
  } else {
    parsed[key] = Math.floor(num)
  }
  return stringify(parsed)
}

/** 账户 setting 是一段自由 JSON：这里只动 proxy，其余键原样带回，避免把别的配置抹掉。 */
export function readAccountProxy(setting?: string | null): string {
  return readString(parseSetting(setting), 'proxy')
}

export function writeAccountProxy(
  setting: string | null | undefined,
  proxy: string
): string {
  return writeString(parseSetting(setting), 'proxy', proxy)
}

export function readAccountProxyId(setting?: string | null): number {
  const value = parseSetting(setting).proxy_id
  return typeof value === 'number' && value > 0 ? value : 0
}

/** 写入/清空 proxy_id（0 = 移除该键）。 */
export function writeAccountProxyId(
  setting: string | null | undefined,
  proxyId: number
): string {
  const parsed = parseSetting(setting)
  if (proxyId > 0) {
    parsed.proxy_id = proxyId
  } else {
    delete parsed.proxy_id
  }
  return JSON.stringify(parsed)
}

/** 账户是否走了代理（列表里要打标记）：实体引用或老字符串任一即可。 */
export function accountHasProxy(setting?: string | null): boolean {
  return readAccountProxyId(setting) > 0 || readAccountProxy(setting) !== ''
}

/** 免密访问：选路接受空 key，出站不发送鉴权头。 */
export function readAccountKeyless(setting?: string | null): boolean {
  return parseSetting(setting).keyless === true
}

export function writeAccountKeyless(
  setting: string | null | undefined,
  keyless: boolean
): string {
  const parsed = parseSetting(setting)
  if (keyless) {
    parsed.keyless = true
  } else {
    delete parsed.keyless
  }
  return stringify(parsed)
}

/** 被「停用规则」停用后的自动恢复探测间隔（分钟）；空 = 走全局默认。 */
export function readAccountProbeInterval(setting?: string | null): string {
  return readNumber(parseSetting(setting), 'probe_interval_min')
}

export function writeAccountProbeInterval(
  setting: string | null | undefined,
  minutes: string
): string {
  return writeNumber(parseSetting(setting), 'probe_interval_min', minutes)
}
