// @muw-owned

import { Link } from '@tanstack/react-router'
import { ChevronLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { getSettingsGroup, settingsGroupPath } from '../groups'

/**
 * 设置窗口内的面包屑 —— 无常驻侧栏时唯一的位置线索。
 *
 * 三段固定：设置（分组卡片页）/ 当前分组（组内列表）/ 当前条目。
 * 窗口拉窄后面包屑整体截断，不换行（窗口标题栏已经显示过一次当前条目）。
 */
export function SettingsBreadcrumb(props: {
  groupId?: string
  /** 当前条目；只在条目页给，分组列表页留空（否则组名会重复一遍） */
  title?: string
}) {
  const { t } = useTranslation()
  const group = props.groupId ? getSettingsGroup(props.groupId) : undefined

  return (
    <nav className='text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs'>
      <Link
        to='/system-settings'
        className='hover:text-foreground inline-flex shrink-0 items-center gap-0.5 transition-colors'
      >
        <ChevronLeft className='size-3.5' aria-hidden='true' />
        {t('Settings')}
      </Link>
      <span aria-hidden='true'>/</span>
      {group ? (
        <>
          {props.title ? (
            <>
              <Link
                to={settingsGroupPath(group.id) as never}
                className='hover:text-foreground shrink-0 transition-colors'
              >
                {t(group.titleKey)}
              </Link>
              <span aria-hidden='true'>/</span>
              <span className='text-foreground truncate'>{props.title}</span>
            </>
          ) : (
            <span className='text-foreground shrink-0'>{t(group.titleKey)}</span>
          )}
        </>
      ) : (
        <span className='text-foreground truncate'>{props.title}</span>
      )}
    </nav>
  )
}
