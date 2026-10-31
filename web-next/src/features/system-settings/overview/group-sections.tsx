// @muw-owned

import { Link } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { SettingsBreadcrumb } from '../components/settings-breadcrumb'
import { getSettingsGroup } from '../groups'

/**
 * 组内列表：一个分组下的 5~12 个条目。
 *
 * 这才是「替代侧栏」的那一层：比起常驻侧栏，它只在需要选条目时占一屏，
 * 选完就进编辑页，窗口多窄都不挤。
 */
export function SettingsGroupSections(props: { groupId: string }) {
  const { t } = useTranslation()
  const group = getSettingsGroup(props.groupId)
  if (!group) return null

  const items = group.getNavItems(t)

  return (
    <div className='flex w-full flex-col gap-3 p-4 sm:p-6'>
      {/* 这一层只到分组，面包屑不再重复组名 */}
      <SettingsBreadcrumb groupId={group.id} />
      <h1 className='text-lg font-semibold'>{t(group.titleKey)}</h1>

      <ul className='border-border/70 divide-border/60 divide-y overflow-hidden rounded-xl border'>
        {items.map((item) => (
          <li key={item.url}>
            <Link
              to={item.url as never}
              className='hover:bg-accent/40 flex min-w-0 items-center gap-2 px-3 py-2.5 text-sm transition-colors'
            >
              <span className='truncate'>{item.title}</span>
              <ChevronRight
                className='text-muted-foreground ms-auto size-4 shrink-0'
                aria-hidden='true'
              />
            </Link>
          </li>
        ))}
      </ul>
    </div>
  )
}
