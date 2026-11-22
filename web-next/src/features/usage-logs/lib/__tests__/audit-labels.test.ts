// @muw-owned
import { createInstance } from 'i18next'
import { describe, expect, test } from 'vitest'

import { SYSTEM_TASK_TYPE_LABEL } from '@/features/system-info/constants'
import en from '@/i18n/locales/en.json'
import fr from '@/i18n/locales/fr.json'
import ja from '@/i18n/locales/ja.json'
import ru from '@/i18n/locales/ru.json'
import vi from '@/i18n/locales/vi.json'
import zhTW from '@/i18n/locales/zh-TW.json'
import zh from '@/i18n/locales/zh.json'

import { BACKEND_AUDIT_ACTIONS } from '../audit-templates.generated'
import { AUDIT_TEMPLATES, renderAuditContent } from '../format'
import { OPTION_KEY_LABELS } from '../option-key-labels'

const LOCALES: Record<string, { translation: Record<string, string> }> = {
  en,
  zh,
  'zh-TW': zhTW,
  fr,
  ja,
  ru,
  vi,
}

async function buildI18n(lng: string) {
  const instance = createInstance()
  await instance.init({
    lng,
    fallbackLng: 'en',
    resources: LOCALES,
  })
  return instance
}

describe('audit labels', () => {
  // 后端声明的每一个动作都必须有展示文案：生成物 + 类型约束是第一道闸门，
  // 这条是运行时的第二道（类型被断言绕过时也能拦住）。
  test('every backend audit action has a display template', () => {
    const missing = BACKEND_AUDIT_ACTIONS.filter(
      (action) => !(action in AUDIT_TEMPLATES)
    )
    expect(missing).toEqual([])
  })

  // 审计记录的「系统设置 更新」显示的是 option 键对应的设置页标签；
  // 标签写上了、七份语言包没跟上，页面上就会露英文——这里当硬约束钉住。
  test('every option key label has all locales', () => {
    const missing: string[] = []
    for (const label of Object.values(OPTION_KEY_LABELS)) {
      for (const [locale, bundle] of Object.entries(LOCALES)) {
        if (!(label in bundle.translation)) {
          missing.push(`${locale}:${label}`)
        }
      }
    }
    expect(missing).toEqual([])
  })

  // 系统任务队列按这张表出可选项与行标题；漏登记会直接显示 task type 原始码。
  test('every system task type label has all locales', () => {
    const missing: string[] = []
    for (const label of Object.values(SYSTEM_TASK_TYPE_LABEL)) {
      for (const [locale, bundle] of Object.entries(LOCALES)) {
        if (!(label in bundle.translation)) {
          missing.push(`${locale}:${label}`)
        }
      }
    }
    expect(missing).toEqual([])
  })

  test('renders a notification setting change with its Chinese label', async () => {
    const i18n = await buildI18n('zh')
    expect(
      renderAuditContent(
        {
          op: { action: 'option.update', params: { key: 'notify.templates' } },
        },
        i18n.t
      )
    ).toBe('修改系统设置 通知模板')
  })

  test('falls back to the raw option key when no label is registered', async () => {
    const i18n = await buildI18n('zh')
    expect(
      renderAuditContent(
        {
          op: {
            action: 'option.update',
            params: { key: 'some_dynamic_setting_group.field' },
          },
        },
        i18n.t
      )
    ).toBe('修改系统设置 some_dynamic_setting_group.field')
  })

  // 自定义通知的 channels 存的是通道 key，展示时换成本地化名字；
  // 模板占位符少一个就会被 hasMissingTemplateParams 拦掉，这里一并钉住。
  test('renders a custom notice with localized channel names', async () => {
    const zhI18n = await buildI18n('zh')
    const enI18n = await buildI18n('en')
    const entry = {
      op: {
        action: 'option.notification_deliver',
        params: {
          count: 2,
          requested: 3,
          skipped: 1,
          channels: 'web,email',
          title: '维护通知',
        },
      },
    }

    expect(renderAuditContent(entry, zhI18n.t)).toBe(
      '已向 3 位用户中的 2 位发送自定义通知（站内消息 · 邮箱）：维护通知（跳过 1 位）'
    )
    expect(renderAuditContent(entry, enI18n.t)).toBe(
      'Sent a custom notice to 2 of 3 user(s) via In-app · Email: 维护通知 (skipped 1)'
    )
  })

  test('renders the newer fallback actions in both languages', async () => {
    const zhI18n = await buildI18n('zh')
    const enI18n = await buildI18n('en')

    expect(
      renderAuditContent(
        { op: { action: 'option.notifications_test', params: {} } },
        zhI18n.t
      )
    ).toBe('发送了一封测试通知')
    expect(
      renderAuditContent(
        { op: { action: 'option.notifications_test', params: {} } },
        enI18n.t
      )
    ).toBe('Sent a test notification')

    expect(
      renderAuditContent(
        { op: { action: 'account.coding_plan_reset', params: { id: '7' } } },
        zhI18n.t
      )
    ).toBe('重置了账户 7 的编码套餐用量')
  })
})
