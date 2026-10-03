import { useLocation } from '@tanstack/react-router'
// @muw-owned
import { useMemo } from 'react'

import type { NavItem } from '@/components/layout/types'
import { useSidebarView } from '@/hooks/use-sidebar-view'

/** Dock / 窗口标题栏共用的扁平导航项 */
export type OsNavItem = {
  title: string
  url: string
  icon?: React.ElementType
  /**
   * 该导航项同样代表的其它地址（侧栏 NavItem 的 activeUrls / configUrls 汇总）。
   * 分区页（绘图日志、/dashboard/flow 之类）不在导航里单独登记，只有这些别名能把
   * 窗口标题与图标认回所属应用；缺了它们标题会退化成原始路径、Dock 丢图标。
   */
  aliases?: string[]
}

/** 导航球弹卡用的分组结构(保留侧栏分组小标题) */
export type OsNavGroup = {
  id: string
  title: string
  items: OsNavItem[]
}

/**
 * 导航项声明的其它地址(activeUrls / configUrls)归一成路径:
 * 去查询串、去末尾斜杠、去重(对象形态的 LinkProps 在导航数据里没人用,只收字符串)。
 */
function collectAliases(item: NavItem): string[] | undefined {
  const raw = [...(item.activeUrls ?? []), ...(item.configUrls ?? [])]
  const paths = raw
    .filter((entry): entry is string => typeof entry === 'string')
    .map((entry) => entry.split(/[?#]/)[0].replace(/\/+$/, ''))
    .filter((entry) => entry.length > 0)
  return paths.length > 0 ? [...new Set(paths)] : undefined
}

/** 把 NavGroup 树展平成带 icon 的链接列表(可折叠组取其子项) */
function flattenNavItems(items: NavItem[], out: OsNavItem[]) {
  for (const item of items) {
    if (item.type === 'chat-presets') continue
    if ('items' in item && item.items) {
      flattenNavItems(item.items as NavItem[], out)
      continue
    }
    if ('url' in item && item.url) {
      out.push({
        title: item.title,
        url: item.url as string,
        icon: item.icon,
        aliases: collectAliases(item),
      })
    }
  }
}

/**
 * OS 桌面壳共用导航数据(分组版):
 * - 复用 useSidebarView(权限/模块开关/i18n 全部继承侧栏语义)
 * - 保留侧栏的分组小标题,供导航球弹卡渲染
 * - 空组过滤(展平后无可见项的组不渲染标题)
 */
export function useOsNavGroups(): OsNavGroup[] {
  const { navGroups } = useSidebarView()

  return useMemo(() => {
    const out: OsNavGroup[] = []
    for (const group of navGroups) {
      const items: OsNavItem[] = []
      flattenNavItems(group.items, items)
      if (items.length > 0) {
        out.push({ id: group.id || group.title, title: group.title, items })
      }
    }
    return out
  }, [navGroups])
}

/**
 * OS 桌面壳共用导航数据(扁平版,Dock 消费)
 */
export function useOsNavItems(): OsNavItem[] {
  const groups = useOsNavGroups()
  return useMemo(() => groups.flatMap((g) => g.items), [groups])
}

/**
 * 按当前 pathname 匹配导航项(最长前缀优先)
 *
 * 兜底:pathname 恰好是某导航项的**父路径**时(如 `/dashboard` → `/dashboard/overview`、
 * `/usage-logs` → `/usage-logs/common`)取导航顺序里的第一个子项。分段页的 index 路由
 * 只是 redirect stub,页面能打开,但匹配不到导航项就会让窗口标题退化成原始路径、
 * Dock/标题栏丢图标(2026-09-13 桌面小组件开窗就是这么撞上的);
 * 这里兜一层,任何"父路径"入口都能落到该分区的默认页。
 */
export function matchOsNavItem(
  items: OsNavItem[],
  url: string
): OsNavItem | undefined {
  // 只认路径:窗口回填的地址会带上查询串(页面把 tab 这类状态放在 URL 上),
  // 直接拿去比会让标题栏与 Dock 的图标/标题全部匹配丢失
  const pathname = url.split(/[?#]/)[0]

  // 导航项声明的别名地址与它的 url 同等对待（侧栏靠 activeUrls 高亮同一个应用的
  // 另一个分区，窗口标题与图标也该跟着认），命中多个时取路径最长的那个
  let best: { item: OsNavItem; path: string } | undefined
  for (const item of items) {
    for (const path of [item.url, ...(item.aliases ?? [])]) {
      if (pathname !== path && !pathname.startsWith(`${path}/`)) continue
      if (!best || path.length > best.path.length) best = { item, path }
    }
  }
  if (best) return best.item

  const parent = pathname.replace(/\/+$/, '')
  if (parent === '' || parent === '/') return undefined
  return items.find((item) => item.url.startsWith(`${parent}/`))
}

/** 当前激活导航项(窗口标题栏用) */
export function useActiveOsNavItem(): OsNavItem | undefined {
  const items = useOsNavItems()
  const pathname = useLocation({ select: (l) => l.pathname })
  return useMemo(() => matchOsNavItem(items, pathname), [items, pathname])
}
