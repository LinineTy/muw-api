/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { describe, expect, it } from 'vitest'

import en from '@/i18n/locales/en.json'
import fr from '@/i18n/locales/fr.json'
import ja from '@/i18n/locales/ja.json'
import ru from '@/i18n/locales/ru.json'
import vi from '@/i18n/locales/vi.json'
import zhTW from '@/i18n/locales/zh-TW.json'
import zh from '@/i18n/locales/zh.json'

import { AUDIT_TEMPLATES } from '../format'

// 审计事件的展示文案 = AUDIT_TEMPLATES 里的英文句子（同时是 i18n key）。
// 新增 action 时最容易漏的是语言包：模板加上了、七份 locale 没跟上，
// 界面上就会直接露英文。这里把「模板 → 七语言」当硬约束钉住。
const LOCALES: Record<string, { translation: Record<string, string> }> = {
  en,
  zh,
  'zh-TW': zhTW,
  fr,
  ja,
  ru,
  vi,
}

describe('audit templates', () => {
  it('every template has a translation in all locales', () => {
    const missing: string[] = []
    for (const [action, template] of Object.entries(AUDIT_TEMPLATES)) {
      for (const [locale, bundle] of Object.entries(LOCALES)) {
        if (!(template in bundle.translation)) {
          missing.push(`${locale}:${action}`)
        }
      }
    }
    expect(missing).toEqual([])
  })
})
