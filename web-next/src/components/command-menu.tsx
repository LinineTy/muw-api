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
import { ArrowRight, ChevronRight, Laptop, Moon, Sun } from 'lucide-react'
import React from 'react'
import { useTranslation } from 'react-i18next'

import { useShellNavigate } from '@/components/layout/components/shell/open'
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from '@/components/ui/command'
import { useSearch } from '@/context/search-context'
import { useTheme } from '@/context/theme-provider'
import { SETTINGS_GROUPS } from '@/features/system-settings/groups'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { ScrollArea } from './ui/scroll-area'

export function CommandMenu() {
  const { t } = useTranslation()
  const { setTheme } = useTheme()
  const { open, setOpen } = useSearch()
  const shellNavigate = useShellNavigate()

  // 用侧边栏视图同一份导航：它已经按角色与侧边栏配置过滤过，
  // 搜索里不会出现用户点不开的页面。
  const { navGroups } = useSidebarView()

  // 设置项：50 项分组藏在设置窗口里，光靠应用入口找不到具体一项（如「邮件」），
  // 这里把它们摊平进搜索；只在输入了关键字时出现，免得空查询时塞满列表。
  const [query, setQuery] = React.useState('')
  const role = useAuthStore((state) => state.auth.user?.role)
  const canSeeSettings = (role ?? 0) >= ROLE.SUPER_ADMIN
  const settingsEntries = React.useMemo(() => {
    if (!canSeeSettings) return []
    return SETTINGS_GROUPS.flatMap((group) => {
      const groupTitle = t(group.titleKey)
      return group.getNavItems(t).map((item) => ({
        ...item,
        groupTitle,
      }))
    })
  }, [canSeeSettings, t])
  const showSettings = query.trim().length > 0 && settingsEntries.length > 0

  const runCommand = React.useCallback(
    (command: () => unknown) => {
      setOpen(false)
      command()
    },
    [setOpen]
  )

  return (
    <CommandDialog modal open={open} onOpenChange={setOpen}>
      <Command>
        <CommandInput
          placeholder={t('Type a command or search...')}
          value={query}
          onValueChange={setQuery}
        />
        <CommandList>
          <ScrollArea className='h-72 pe-1'>
            <CommandEmpty>{t('No results found.')}</CommandEmpty>
            {navGroups.map((group) => (
              <CommandGroup key={group.id || group.title} heading={group.title}>
                {group.items.map((navItem, i) => {
                  if (navItem.url) {
                    return (
                      <CommandItem
                        key={`${navItem.url}-${i}`}
                        value={navItem.title}
                        onSelect={() => {
                          runCommand(() => shellNavigate(navItem.url as string))
                        }}
                      >
                        <div className='flex size-4 items-center justify-center'>
                          <ArrowRight className='text-muted-foreground/80 size-2' />
                        </div>
                        {navItem.title}
                      </CommandItem>
                    )
                  }

                  return navItem.items?.map((subItem, i) => (
                    <CommandItem
                      key={`${navItem.title}-${subItem.url}-${i}`}
                      value={`${navItem.title}-${subItem.url}`}
                      onSelect={() => {
                        runCommand(() => shellNavigate(subItem.url as string))
                      }}
                    >
                      <div className='flex size-4 items-center justify-center'>
                        <ArrowRight className='text-muted-foreground/80 size-2' />
                      </div>
                      {navItem.title} <ChevronRight /> {subItem.title}
                    </CommandItem>
                  ))
                })}
              </CommandGroup>
            ))}
            {showSettings && (
              <>
                <CommandSeparator />
                <CommandGroup heading={t('Settings')}>
                  {settingsEntries.map((entry) => (
                    <CommandItem
                      key={entry.url}
                      value={`${entry.groupTitle} ${entry.title} ${entry.url}`}
                      onSelect={() => {
                        runCommand(() => shellNavigate(entry.url))
                      }}
                    >
                      <div className='flex size-4 items-center justify-center'>
                        <ArrowRight className='text-muted-foreground/80 size-2' />
                      </div>
                      {entry.title}
                      <CommandShortcut>{entry.groupTitle}</CommandShortcut>
                    </CommandItem>
                  ))}
                </CommandGroup>
              </>
            )}
            <CommandSeparator />
            <CommandGroup heading='Theme'>
              <CommandItem onSelect={() => runCommand(() => setTheme('light'))}>
                <Sun /> <span>{t('Light')}</span>
              </CommandItem>
              <CommandItem onSelect={() => runCommand(() => setTheme('dark'))}>
                <Moon className='scale-90' />
                <span>{t('Dark')}</span>
              </CommandItem>
              <CommandItem
                onSelect={() => runCommand(() => setTheme('system'))}
              >
                <Laptop />
                <span>{t('System')}</span>
              </CommandItem>
            </CommandGroup>
          </ScrollArea>
        </CommandList>
      </Command>
    </CommandDialog>
  )
}
