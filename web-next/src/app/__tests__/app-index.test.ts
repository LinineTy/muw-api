// @muw-owned

import { describe, expect, test } from 'vitest'

import { indexLetter, sortForIndex, usedLetters } from '../app-index'

describe('indexLetter', () => {
  test('拉丁标题取首字母', () => {
    expect(indexLetter('Channels')).toBe('C')
    expect(indexLetter('api keys')).toBe('A')
    expect(indexLetter('IP Analysis')).toBe('I')
  })

  test('中文标题取拼音首字母', () => {
    expect(indexLetter('渠道')).toBe('Q')
    expect(indexLetter('账户')).toBe('Z')
    expect(indexLetter('模型')).toBe('M')
    expect(indexLetter('安全与访问')).toBe('A')
    expect(indexLetter('使用日志')).toBe('S')
    expect(indexLetter('运营统计')).toBe('Y')
    expect(indexLetter('图床')).toBe('T')
    expect(indexLetter('风控中心')).toBe('F')
    expect(indexLetter('二步验证')).toBe('E')
  })

  test('数字与符号归 #', () => {
    expect(indexLetter('2026 报表')).toBe('#')
    expect(indexLetter('')).toBe('#')
    expect(indexLetter('   ')).toBe('#')
  })
})

describe('sortForIndex', () => {
  test('先按索引字母，再按拼音排序', () => {
    expect(
      sortForIndex(['账户', '安全与访问', 'Channels', '模型'], (v) => v, 'zh')
    ).toEqual(['安全与访问', 'Channels', '模型', '账户'])
  })
})

describe('usedLetters', () => {
  test('只报出现过的字母，`#` 排在最后', () => {
    expect(usedLetters(['账户', 'Channels', '2026'], (v) => v)).toEqual([
      'C',
      'Z',
      '#',
    ])
  })
})
