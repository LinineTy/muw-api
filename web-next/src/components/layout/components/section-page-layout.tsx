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
import {
  Children,
  isValidElement,
  useState,
  type ReactElement,
  type ReactNode,
} from 'react'

import { useContentCompact } from '@/app/content-compact-context'
import { cn } from '@/lib/utils'

import { Main } from './main'
import { PageFooterProvider } from './page-footer'

type SlotProps = { children?: ReactNode }

function SectionPageLayoutTitle(_props: SlotProps) {
  return null
}
SectionPageLayoutTitle.displayName = 'SectionPageLayout.Title'

function SectionPageLayoutActions(_props: SlotProps) {
  return null
}
SectionPageLayoutActions.displayName = 'SectionPageLayout.Actions'

function SectionPageLayoutContent(_props: SlotProps) {
  return null
}
SectionPageLayoutContent.displayName = 'SectionPageLayout.Content'

function SectionPageLayoutBreadcrumb(_props: SlotProps) {
  return null
}
SectionPageLayoutBreadcrumb.displayName = 'SectionPageLayout.Breadcrumb'

export type SectionPageLayoutProps = {
  children: ReactNode
  fixedContent?: boolean
  stackActionsOnMobile?: boolean
}

export function SectionPageLayout(props: SectionPageLayoutProps) {
  const [footerContainer, setFooterContainer] = useState<HTMLDivElement | null>(
    null
  )
  // 窗口被拉窄（容器 < CONTENT_COMPACT_WIDTH）时按手机排：标题与操作竖排、边距收紧
  const compact = useContentCompact()

  let title: ReactNode = null
  let actions: ReactNode = null
  let content: ReactNode = null
  let breadcrumb: ReactNode = null

  Children.forEach(props.children, (node) => {
    if (!isValidElement(node)) return
    const child = node as ReactElement<SlotProps>
    if (child.type === SectionPageLayoutTitle) title = child.props.children
    else if (child.type === SectionPageLayoutActions) {
      actions = child.props.children
    } else if (child.type === SectionPageLayoutContent) {
      content = child.props.children
    } else if (child.type === SectionPageLayoutBreadcrumb) {
      breadcrumb = child.props.children
    }
  })

  return (
    <PageFooterProvider container={footerContainer}>
      <Main>
        <div
          data-page-block='header'
          className={cn(
            'shrink-0',
            compact
              ? 'px-2.5 pt-2.5 pb-2'
              : 'px-3 pt-3 pb-2.5 sm:px-4 sm:pt-5 sm:pb-3'
          )}
        >
          {breadcrumb != null && (
            <div className={compact ? 'mb-1.5' : 'mb-2 sm:mb-3'}>
              {breadcrumb}
            </div>
          )}
          <div
            className={cn(
              'flex',
              compact
                ? 'flex-col items-start gap-2'
                : 'flex-wrap items-center justify-between gap-x-3 gap-y-2 sm:gap-x-4'
            )}
          >
            <div
              className={cn(
                'min-w-0',
                compact
                  ? 'w-full'
                  : props.stackActionsOnMobile
                    ? 'flex-1 max-sm:basis-full'
                    : 'flex-1'
              )}
            >
              <h2
                className={cn(
                  'truncate font-bold tracking-tight',
                  compact ? 'text-sm' : 'text-base sm:text-lg'
                )}
              >
                {title}
              </h2>
            </div>
            {actions != null && (
              <div
                className={cn(
                  'flex max-w-full flex-wrap items-center gap-2',
                  compact
                    ? 'w-full justify-start'
                    : 'shrink-0 justify-end sm:gap-x-4'
                )}
              >
                {actions}
              </div>
            )}
          </div>
        </div>

        <div
          className={cn(
            'min-h-0 flex-1 pt-1',
            props.fixedContent ? 'overflow-hidden' : 'overflow-auto',
            compact ? 'px-2.5 pb-2.5' : 'px-3 pb-3 sm:px-4 sm:pt-1.5 sm:pb-4'
          )}
        >
          {content}
        </div>

        <div
          ref={setFooterContainer}
          data-slot='page-footer'
          className={cn(
            'bg-background shrink-0 border-t empty:hidden',
            compact ? 'px-2.5 py-2' : 'px-3 py-2.5 sm:px-4 sm:py-3'
          )}
        />
      </Main>
    </PageFooterProvider>
  )
}

SectionPageLayout.Title = SectionPageLayoutTitle
SectionPageLayout.Actions = SectionPageLayoutActions
SectionPageLayout.Content = SectionPageLayoutContent
SectionPageLayout.Breadcrumb = SectionPageLayoutBreadcrumb
