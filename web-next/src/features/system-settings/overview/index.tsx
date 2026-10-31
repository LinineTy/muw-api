// @muw-owned

import { Link } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import {
  countSettingsSections,
  SETTINGS_GROUPS,
  settingsGroupPath,
} from '../groups'

/**
 * 设置首页：分组卡片。
 *
 * 窗口里没有常驻侧栏，进入设置的第一屏就是「有哪些组」——卡片本身就是导航，
 * 一屏能看到全部 8 组，窗口拉窄自动换列。
 */
export function SettingsOverview() {
  const { t } = useTranslation()

  return (
    <div className='flex w-full flex-col gap-4 p-4 sm:p-6'>
      <header className='flex flex-wrap items-baseline gap-x-3 gap-y-1'>
        <h1 className='text-lg font-semibold'>{t('System Settings')}</h1>
        <p className='text-muted-foreground text-xs'>
          {t('{{count}} sections', { count: countSettingsSections(t) })}
        </p>
      </header>

      <div className='grid grid-cols-2 gap-2.5 sm:gap-3 lg:grid-cols-3 xl:grid-cols-4'>
        {SETTINGS_GROUPS.map((group) => {
          const count = group.getNavItems(t).length
          const Icon = group.icon
          return (
            <Link
              key={group.id}
              to={settingsGroupPath(group.id) as never}
              className={cn(
                'group border-border/70 bg-card/50 hover:bg-accent/40',
                'flex min-w-0 flex-col gap-2 rounded-xl border p-3 transition-colors',
                'focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none'
              )}
            >
              <span className='bg-primary/15 text-primary flex size-7 items-center justify-center rounded-lg'>
                <Icon className='size-4' aria-hidden='true' />
              </span>
              <span className='flex min-w-0 items-center gap-1'>
                <span className='truncate text-sm font-medium'>
                  {t(group.titleKey)}
                </span>
                <ChevronRight
                  className='text-muted-foreground group-hover:text-foreground size-3.5 shrink-0 transition-colors'
                  aria-hidden='true'
                />
              </span>
              <span className='text-muted-foreground text-[11px]'>
                {t('{{count}} sections', { count })}
              </span>
            </Link>
          )
        })}
      </div>
    </div>
  )
}
