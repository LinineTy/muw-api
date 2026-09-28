// @muw-owned

import { Search } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import type { AppEntry, AppScope } from './types'
import { useVisibleApps } from './use-visible-apps'

/** 按标题首字母分组，用于 A-Z 索引 */
function groupByLetter(apps: AppEntry[], label: (app: AppEntry) => string) {
  const groups = new Map<string, AppEntry[]>()
  for (const app of apps) {
    const letter = (label(app)[0] ?? '#').toUpperCase()
    const bucket = groups.get(letter)
    if (bucket) bucket.push(app)
    else groups.set(letter, [app])
  }
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b, 'en'))
    .map(([letter, items]) => ({ letter, items }))
}

/**
 * 应用抽屉：一片图标 + 搜索 + A-Z。
 *
 * 普通视图只放普通应用；管理员多一个入口切到管理视图，切换时整片图标替换，
 * 搜索与 A-Z 是共用部件、不随切换消失。搜索只搜应用名，也只搜当前视图。
 */
export function AppDrawer(props: { onOpenApp: (app: AppEntry) => void }) {
  const { t } = useTranslation()
  const [scope, setScope] = useState<AppScope>('user')
  const [query, setQuery] = useState('')
  const listRef = useRef<HTMLDivElement>(null)
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = (userRole ?? 0) >= ROLE.ADMIN

  const userApps = useVisibleApps('user')
  const adminApps = useVisibleApps('admin')
  const apps = scope === 'admin' ? adminApps : userApps

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    if (!keyword) return apps
    return apps.filter((app) => t(app.title).toLowerCase().includes(keyword))
  }, [apps, query, t])

  const groups = useMemo(
    () => groupByLetter(filtered, (app) => t(app.title)),
    [filtered, t]
  )

  const scrollToLetter = (letter: string) => {
    const target = listRef.current?.querySelector<HTMLElement>(
      `[data-letter="${letter}"]`
    )
    target?.scrollIntoView({ block: 'start' })
  }

  return (
    <div className='flex h-full min-h-0 flex-col'>
      <div className='flex items-center gap-2 px-1 pb-3'>
        <div className='relative flex-1'>
          <Search className='pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground' />
          <Input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={t('Search apps')}
            className='pl-8'
          />
        </div>
        {isAdmin && (
          <button
            type='button'
            onClick={() => setScope((s) => (s === 'admin' ? 'user' : 'admin'))}
            className={cn(
              'h-9 shrink-0 rounded-md border px-3 text-sm transition-colors',
              scope === 'admin'
                ? 'border-transparent bg-primary text-primary-foreground'
                : 'bg-background hover:bg-accent'
            )}
          >
            {t('Admin')}
          </button>
        )}
      </div>

      <div className='relative flex min-h-0 flex-1'>
        <div
          ref={listRef}
          className='flex-1 overflow-y-auto pr-6 pl-1'
          data-testid='app-drawer-list'
        >
          {groups.map(({ letter, items }) => (
            <section key={letter} data-letter={letter}>
              <h3 className='sticky top-0 z-10 bg-background/95 py-1 text-xs font-medium text-muted-foreground backdrop-blur'>
                {letter}
              </h3>
              <div className='grid grid-cols-4 gap-2 pb-4 sm:grid-cols-5 md:grid-cols-6'>
                {items.map((app) => (
                  <button
                    key={app.id}
                    type='button'
                    onClick={() => props.onOpenApp(app)}
                    className='flex flex-col items-center gap-2 rounded-xl p-2 transition-colors hover:bg-accent'
                    data-testid={`app-tile-${app.id}`}
                  >
                    <span className='flex size-11 items-center justify-center rounded-2xl bg-muted'>
                      <app.icon className='size-5' />
                    </span>
                    <span className='line-clamp-2 text-center text-xs leading-tight'>
                      {t(app.title)}
                    </span>
                  </button>
                ))}
              </div>
            </section>
          ))}
          {groups.length === 0 && (
            <p className='py-8 text-center text-sm text-muted-foreground'>
              {t('No results')}
            </p>
          )}
        </div>

        <nav
          aria-label={t('Index')}
          className='flex w-5 flex-col items-center justify-center gap-px py-2'
        >
          {groups.map(({ letter }) => (
            <button
              key={letter}
              type='button'
              onClick={() => scrollToLetter(letter)}
              className='w-full text-[10px] leading-tight text-muted-foreground hover:text-foreground'
            >
              {letter}
            </button>
          ))}
        </nav>
      </div>
    </div>
  )
}
