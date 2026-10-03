// @muw-owned

/**
 * 抽屉右侧字母索引条的口径。
 *
 * A-Z 条固定是 26 个拉丁字母、不随界面语言变化：中文标题按**拼音首字母**归档
 * （「渠道」→ Q、「模型」→ M），拉丁字母直接取首字母，其余（数字、符号）归 `#`。
 *
 * 拼音首字母不查表 —— 用 `Intl.Collator` 的拼音排序，把汉字与 23 个锚点字二分
 * 比较得出所在区间（拼音里没有 I / U / V 声母）。这样七种界面语言共用一套逻辑，
 * 不需要为中文单独维护一张首字母表。
 */

/** 锚点字：每个声母取一个常用字，二分时用它定位区间 */
const PINYIN_ANCHORS: ReadonlyArray<readonly [string, string]> = [
  ['A', '阿'],
  ['B', '八'],
  ['C', '擦'],
  ['D', '搭'],
  ['E', '蛾'],
  ['F', '发'],
  ['G', '噶'],
  ['H', '哈'],
  ['J', '击'],
  ['K', '喀'],
  ['L', '垃'],
  ['M', '妈'],
  ['N', '拿'],
  ['O', '哦'],
  ['P', '怕'],
  ['Q', '期'],
  ['R', '然'],
  ['S', '撒'],
  ['T', '塌'],
  ['W', '挖'],
  ['X', '昔'],
  ['Y', '压'],
  ['Z', '匝'],
]

/** A-Z 条上固定渲染的字母（`#` 只在真有条目时补在末尾） */
export const INDEX_LETTERS = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'] as const

const PINYIN_COLLATOR = new Intl.Collator('zh-Hans-u-co-pinyin')
const HAN = /[\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]/
const LATIN = /^[a-z]$/i

/** 标题的索引字母 */
export function indexLetter(label: string): string {
  const [first] = [...label.trim()]
  if (!first) return '#'
  if (LATIN.test(first)) return first.toUpperCase()
  if (!HAN.test(first)) return '#'
  return pinyinInitial(first)
}

/** 当前界面语言的排序规则：中文走拼音，其余按各自语言 */
export function collatorFor(locale: string): Intl.Collator {
  const pinyin = locale.toLowerCase().startsWith('zh')
  return new Intl.Collator(pinyin ? 'zh-Hans-u-co-pinyin' : locale, {
    numeric: true,
  })
}

/** 抽屉里的顺序：先索引字母，再按界面语言本地排序 */
export function sortForIndex<T>(
  items: readonly T[],
  label: (item: T) => string,
  locale: string
): T[] {
  const collator = collatorFor(locale)
  return [...items].sort((a, b) => {
    const left = label(a)
    const right = label(b)
    const byLetter = indexLetter(left).localeCompare(indexLetter(right), 'en')
    if (byLetter !== 0) return byLetter
    return collator.compare(left, right)
  })
}

/** 列表里出现过的索引字母（升序，`#` 在最后） */
export function usedLetters<T>(
  items: readonly T[],
  label: (item: T) => string
): string[] {
  const seen = new Set(items.map((item) => indexLetter(label(item))))
  const letters = INDEX_LETTERS.filter((letter) => seen.has(letter))
  return seen.has('#') ? [...letters, '#'] : [...letters]
}

/** 汉字 → 拼音首字母 */
function pinyinInitial(char: string): string {
  let low = 0
  let high = PINYIN_ANCHORS.length - 1
  let hit = 0
  while (low <= high) {
    const mid = (low + high) >> 1
    if (PINYIN_COLLATOR.compare(PINYIN_ANCHORS[mid][1], char) <= 0) {
      hit = mid
      low = mid + 1
    } else {
      high = mid - 1
    }
  }
  return PINYIN_ANCHORS[hit][0]
}
