// @muw-owned
// Guards surface ownership: feature code may only pass layout/size utilities to
// design-system primitives. Colours, borders, radii, shadows, ring and padding
// belong to the primitives and the theme layer.
//
//   node scripts/check-surfaces.mjs                  # report, fail on new sites
//   node scripts/check-surfaces.mjs --update-baseline
import fs from 'node:fs'
import path from 'node:path'

const ROOT = path.resolve('src')
const BASELINE = path.resolve('scripts/surface-baseline.json')
const SKIP = ['components/ui/', 'components/data-table/', 'components/layout/']
// 只拦「表面颜色」——主题该管、业务不该自己写的那一类。
// 线宽/线型(border-t / border-2 / border-dashed)、圆角、投影、内边距、文字色都是
// 局部合理的排版/布局选择,不在此列(一刀切会淹掉真问题:实测噪声比约 4:1)。
const SURFACE =
  /(?<![\w-])(bg-[a-z0-9-]+(?:\/\d+)?|border-[a-z0-9-]+(?:\/\d+)?|ring-[a-z0-9-]+(?:\/\d+)?)(?![\w-])/g
// 不是颜色的后缀:方向/宽度/线型/描边位置/背景绘制区域
const NON_COLOUR = new Set([
  't',
  'r',
  'b',
  'l',
  'x',
  'y',
  's',
  'e',
  'none',
  'dashed',
  'dotted',
  'solid',
  'double',
  'hidden',
  'inset',
  'offset',
  'transparent',
  'current',
  'inherit',
  'clip-padding',
  'clip-border',
  'clip-content',
  'clip-text',
  'origin-border',
  'origin-padding',
  'origin-content',
  'no-repeat',
  'repeat',
  'repeat-x',
  'repeat-y',
  'cover',
  'contain',
  'center',
  'top',
  'bottom',
  'left',
  'right',
  'fixed',
  'local',
  'scroll',
  'auto',
])
const isColour = (cls) => {
  const m = /^(bg|border|ring)-(.+?)(?:\/\d+)?$/.exec(cls)
  if (!m) return false
  const suffix = m[2]
  if (NON_COLOUR.has(suffix)) return false
  if (/^\d+$/.test(suffix)) return false // border-2 / ring-1
  if (suffix.startsWith('[')) return false // 任意值:交给人工判断
  if (suffix.startsWith('gradient-')) return false
  return true
}
// 不拦:裸 border / border-t / border-dashed / border-0(线宽线型)、rounded-*(圆角)、
//       shadow-*(投影)、p*-*(内边距)、text-*(排版配色) —— 这些是局部合理的排版/布局选择,
//       一刀切会淹掉真问题(实测噪声比约 4:1)。
;/(?<![\w-])(bg-[a-z0-9-]+(?:\/\d+)?|border-[a-z0-9-]+(?:\/\d+)?|ring-[a-z0-9-]+(?:\/\d+)?)(?![\w-])/g
const JSX =
  /<([A-Z][A-Za-z0-9]*)\b[^>]*?className=(?:\{cn\(\s*)?(['"`])([^'"`]*)/gs

function walk(dir, out = []) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name)
    if (e.isDirectory()) walk(p, out)
    else if (/\.(tsx|ts)$/.test(e.name)) out.push(p)
  }
  return out
}

const hits = []
for (const file of walk(ROOT)) {
  const rel = path.relative(path.resolve('.'), file)
  if (SKIP.some((s) => rel.includes(s))) continue
  const text = fs.readFileSync(file, 'utf8')
  for (const m of text.matchAll(JSX)) {
    const bad = [...new Set(m[3].match(SURFACE) ?? [])].filter(isColour)
    if (!bad.length) continue
    const line = text.slice(0, m.index).split('\n').length
    // key 用"文件+组件+类名"而不是行号:改别处导致的换行不该算成新越权
    hits.push({
      key: `${rel}::${m[1]}::${bad.slice(0, 4).join(',')}`,
      line,
      tag: m[1],
      classes: bad.slice(0, 4),
    })
  }
}

const update = process.argv.includes('--update-baseline')
const baseline = fs.existsSync(BASELINE)
  ? new Set(JSON.parse(fs.readFileSync(BASELINE, 'utf8')))
  : new Set()
if (update) {
  const uniq = [...new Set(hits.map((h) => h.key))].sort()
  fs.writeFileSync(BASELINE, `${JSON.stringify(uniq, null, 0)}\n`)
  console.log(`baseline updated: ${hits.length} sites`)
  process.exit(0)
}
const fresh = hits.filter((h) => !baseline.has(h.key))
console.log(`surface overrides: ${hits.length} total, ${fresh.length} new`)
for (const h of fresh.slice(0, 40)) console.log(`  ${h.key}  (line ${h.line})`)
if (fresh.length) {
  console.log(
    '\nPass layout/size classes only; put colour/border/radius/shadow/padding in the primitive.'
  )
  process.exit(1)
}
