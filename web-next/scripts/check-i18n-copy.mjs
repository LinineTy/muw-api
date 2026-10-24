/**
 * 检查 toast 文案是否走了 i18n：toast.success/error/info/warning 的参数里
 * 不允许出现未包 t() 的裸字符串字面量（否则界面永远显示英文）。
 *
 * 用法：node scripts/check-i18n-copy.mjs
 */
import fs from 'node:fs/promises'
import path from 'node:path'

const ROOT = 'src'
const CALL = /toast\.(success|error|info|warning)\(/g
const STRING_LITERAL = /['"`][^'"`]*[A-Za-z][^'"`]*['"`]/

async function* walk(dir) {
  for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (entry.name === '__tests__') continue
      yield* walk(full)
    } else if (/\.(ts|tsx)$/.test(entry.name)) {
      yield full
    }
  }
}

const problems = []

for await (const file of walk(ROOT)) {
  const src = await fs.readFile(file, 'utf8')
  CALL.lastIndex = 0
  let match
  while ((match = CALL.exec(src)) !== null) {
    const start = match.index + match[0].length
    let depth = 1
    let i = start
    while (i < src.length && depth > 0 && i - start < 600) {
      if (src[i] === '(') depth += 1
      else if (src[i] === ')') depth -= 1
      i += 1
    }
    const args = src.slice(start, i - 1)
    if (args.includes('t(')) continue
    if (!STRING_LITERAL.test(args)) continue
    const line = src.slice(0, match.index).split('\n').length
    problems.push(`${file}:${line}  ${args.trim().slice(0, 80)}`)
  }
}

if (problems.length === 0) {
  console.log('✔ toast 文案全部走 t()')
  process.exit(0)
}

console.error(
  `✗ ${problems.length} 处 toast 文案是裸字符串（界面会显示英文）：`
)
for (const p of problems) console.error(`  ${p}`)
process.exit(1)
