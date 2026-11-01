// @muw-owned
// Guards the surface/theme contract: "透不透"必须由 token 决定，不能散落在组件或
// 主题层的个案补丁里。
//
//   node scripts/check-theme-surfaces.mjs                  # 报新增越界，失败
//   node scripts/check-theme-surfaces.mjs --update-baseline
//
// 两类规则：
//   1. 组件（src/**/*.tsx）不得引用 --glass-* 变量、不得写 backdrop-blur-[var(…)]
//      —— 玻璃配方归主题层（白名单：主题抽屉/取色/窗口主题同步那几个文件）。
//   2. theme-presets.css 不得按单个 data-slot 声明 background-color / backdrop-filter
//      —— 这类"个案补丁"就是表面写法散落的源头；要改请改 token 或走 data-shell-surface。
// 存量已冻结进 scripts/theme-baseline.json，新增即失败。
import fs from 'node:fs'
import path from 'node:path'

const ROOT = path.resolve('src')
const PRESETS = path.resolve('src/styles/theme-presets.css')
const BASELINE = path.resolve('scripts/theme-baseline.json')

const GLASS_ALLOW_FILES = [
  'src/lib/theme-customization.ts',
  'src/lib/glass-accent-hue.ts',
  'src/lib/os-window-theme.ts',
  'src/components/config-drawer.tsx',
  'src/context/theme-customization-provider.tsx',
]

const hits = []
function push(key, detail) {
  hits.push({ key, detail })
}

function walk(dir, out = []) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name)
    if (e.isDirectory()) walk(p, out)
    else if (/\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name)) {
      out.push(p)
    }
  }
  return out
}

// 规则 1：组件里的玻璃变量 / 变量模糊
for (const file of walk(ROOT)) {
  const rel = path.relative(path.resolve('.'), file)
  const text = fs.readFileSync(file, 'utf8')
  const lines = text.split('\n')
  lines.forEach((line, i) => {
    if (line.trim().startsWith('*') || line.trim().startsWith('//')) return
    if (/--glass-(?![t]\b)/.test(line) && !GLASS_ALLOW_FILES.includes(rel)) {
      if (/var\(--glass-/.test(line)) {
        push(
          `${rel}:${i + 1}:glass-var`,
          `组件引用了 --glass-*：${line.trim().slice(0, 80)}`
        )
      }
    }
    if (/backdrop-blur-\[var\(/.test(line)) {
      push(
        `${rel}:${i + 1}:blur-var`,
        `组件里写了变量模糊：${line.trim().slice(0, 80)}`
      )
    }
  })
}

// 规则 2：theme-presets.css 里按单个 data-slot 刷表面
{
  const src = fs.readFileSync(PRESETS, 'utf8')
  const lines = src.split('\n')
  let i = 0
  while (i < src.length) {
    const braceIdx = src.indexOf('{', i)
    if (braceIdx === -1) break
    const sel = src.slice(i, braceIdx)
    let depth = 1
    let j = braceIdx + 1
    while (j < src.length && depth > 0) {
      if (src[j] === '{') depth++
      else if (src[j] === '}') depth--
      j++
    }
    const body = src.slice(braceIdx + 1, j - 1)
    const compactSel = sel.replace(/\s+/g, ' ').trim()
    const slotSel = sel
      .replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/\s+/g, ' ')
      .trim()
    if (
      /\[data-slot=/.test(slotSel) &&
      /(^|\n)\s*(background-color|backdrop-filter):/.test(body)
    ) {
      const slots = [
        ...new Set(slotSel.match(/\[data-slot='[a-z-]+'\]/g) || []),
      ].join(' ')
      push(
        `theme-presets.css:slot-surface:${slots || compactSel.slice(0, 80)}`,
        `按组件刷表面：${slots || compactSel.slice(0, 80)}`
      )
    }
    i = j
  }
}

// 规则 3：任何地方写死模糊半径（backdrop-filter: blur(<数字>px)）—— 玻璃厚度滑条管不到它
{
  const src = fs.readFileSync(PRESETS, 'utf8')
  src.split('\n').forEach((line, i) => {
    const m = /backdrop-filter:\s*blur\((\d+)px\)/.exec(line)
    if (m) {
      push(
        `theme-presets.css:hardcoded-blur:${m[1]}px`,
        `写死的模糊半径 ${m[1]}px：${line.trim().slice(0, 70)}`
      )
    }
  })
}

// 规则 3：任何地方写死模糊半径（backdrop-filter: blur(<数字>px)）—— 玻璃厚度滑条管不到它
{
  const src = fs.readFileSync(PRESETS, 'utf8')
  src.split('\n').forEach((line, i) => {
    const m = /backdrop-filter:\s*blur\((\d+)px\)/.exec(line)
    if (m) {
      push(
        `theme-presets.css:hardcoded-blur:${m[1]}px`,
        `写死的模糊半径 ${m[1]}px：${line.trim().slice(0, 70)}`
      )
    }
  })
}

const update = process.argv.includes('--update-baseline')
const baseline = fs.existsSync(BASELINE)
  ? new Set(JSON.parse(fs.readFileSync(BASELINE, 'utf8')))
  : new Set()
if (update) {
  fs.writeFileSync(
    BASELINE,
    `${JSON.stringify([...new Set(hits.map((h) => h.key))].sort(), null, 0)}\n`
  )
  console.log(`baseline updated: ${hits.length} entries`)
  process.exit(0)
}

const fresh = hits.filter((h) => !baseline.has(h.key))
if (!fresh.length) {
  console.log(`theme surfaces: ok (${hits.length} known, 0 new)`)
  process.exit(0)
}
console.log(`theme surfaces: ${hits.length} total, ${fresh.length} new\n`)
for (const h of fresh) console.log(`  ${h.detail}  [${h.key}]`)
console.log(
  '\n表面颜色/模糊请走 token（--surface-*）或 data-shell-surface；组件里不要引用 --glass-*。'
)
process.exit(1)
