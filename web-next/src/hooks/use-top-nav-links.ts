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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import { parseHeaderNavModulesFromStatus } from '@/lib/nav-modules'
import { useAuthStore } from '@/stores/auth-store'

export type TopNavLink = {
  title: string
  href: string
  disabled?: boolean
  requiresAuth?: boolean
  external?: boolean
}

/**
 * Generate top navigation links based on HeaderNavModules configuration from backend /api/status
 * Backend format example (stringified JSON):
 * {
 *   home: true,
 *   console: true,
 *   pricing: { enabled: true, requireAuth: false, hideEntry: false },
 *   rankings: { enabled: true, requireAuth: false, hideEntry: false },
 *   modelHealth: { enabled: true, requireAuth: true, hideEntry: false },
 *   // enabled=false 是模块下线（页面进不去）；hideEntry=true 只隐藏本入口。
 *   docs: true,
 *   about: true
 * }
 */
export function useTopNavLinks(): TopNavLink[] {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { auth } = useAuthStore()

  // Parse HeaderNavModules
  const modules = useMemo(() => {
    return parseHeaderNavModulesFromStatus(
      status as Record<string, unknown> | null
    )
  }, [status])

  // Documentation link (may be external)
  const docsLink: string | undefined = status?.docs_link as string | undefined

  const isAuthed = !!auth?.user

  const links: TopNavLink[] = []

  // Home
  if (modules?.home !== false) {
    links.push({ title: t('Home'), href: '/' })
  }

  // Console -> the component shell, which resolves to the desktop shell on
  // wide screens and the mobile shell on narrow ones.
  if (modules?.console !== false) {
    links.push({ title: t('Console'), href: '/next' })
  }

  // Pricing
  const pricing = modules?.pricing
  if (
    pricing &&
    typeof pricing === 'object' &&
    pricing.enabled &&
    !pricing.hideEntry
  ) {
    const requiresAuth = pricing.requireAuth && !isAuthed
    links.push({ title: t('Model Square'), href: '/pricing', requiresAuth })
  }

  // Rankings
  const rankings = modules?.rankings
  if (
    rankings &&
    typeof rankings === 'object' &&
    rankings.enabled &&
    !rankings.hideEntry
  ) {
    const requiresAuth = rankings.requireAuth && !isAuthed
    links.push({ title: t('Rankings'), href: '/rankings', requiresAuth })
  }

  // Model Health：与上面两个同款门槛，入口可单独隐藏。
  const modelHealth = modules?.modelHealth
  if (
    modelHealth &&
    typeof modelHealth === 'object' &&
    modelHealth.enabled &&
    !modelHealth.hideEntry
  ) {
    const requiresAuth = modelHealth.requireAuth && !isAuthed
    links.push({
      title: t('Model Health'),
      href: '/model-health',
      requiresAuth,
    })
  }

  // Docs (supports external links)
  if (modules?.docs !== false) {
    if (docsLink) {
      links.push({ title: t('Docs'), href: docsLink, external: true })
    } else {
      links.push({ title: t('Docs'), href: '/docs' })
    }
  }

  // About
  if (modules?.about !== false) {
    links.push({ title: t('About'), href: '/about' })
  }

  // Custom links (admin-defined), rendered after the built-in modules
  for (const link of modules?.customLinks ?? []) {
    if (!link.enabled) continue
    links.push({
      title: link.title,
      href: link.href,
      external: isExternalHref(link.href),
    })
  }

  return links
}

/**
 * Heuristic for whether a custom link href points outside the SPA.
 * Matches any scheme (`https:`, `mailto:`, ...) and protocol-relative
 * `//` URLs; paths starting with `/` are treated as internal routes.
 */
function isExternalHref(href: string): boolean {
  return /^(?:[a-z][a-z\d+.-]*:|\/\/)/i.test(href)
}
