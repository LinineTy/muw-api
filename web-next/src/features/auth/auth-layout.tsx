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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { cn } from '@/lib/utils'

type AuthLayoutProps = {
  children: React.ReactNode
  /** 内容列宽（px 断点用 sm:）：默认按设计稿 464，双栏等更宽的页面可以放宽 */
  contentWidthClassName?: string
}

export function AuthLayout({
  children,
  contentWidthClassName = 'sm:w-[464px]',
}: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()
  const { status } = useStatus()
  const year = new Date().getFullYear()

  return (
    <div data-slot='auth-layout' className='relative grid min-h-svh max-w-none'>
      <Link
        to='/'
        className='absolute top-4 left-4 layer-1 flex items-center gap-2 transition-opacity hover:opacity-80 sm:top-8 sm:left-8'
      >
        <div className='relative h-8 w-8'>
          {loading ? (
            <Skeleton className='absolute inset-0 rounded-full' />
          ) : (
            <img
              src={logo}
              alt={t('Logo')}
              className='h-8 w-8 rounded-full object-cover'
            />
          )}
        </div>
        {loading ? (
          <Skeleton className='h-6 w-24' />
        ) : (
          <h1 className='text-xl font-medium'>{systemName}</h1>
        )}
      </Link>
      {/* 页脚：版权 + 法务入口固定在左下（设计稿：底栏不写版本号） */}
      <div className='text-muted-foreground absolute bottom-4 left-4 layer-1 flex flex-wrap items-center gap-3 text-xs sm:bottom-8 sm:left-8'>
        <span>
          © {year} {systemName}
        </span>
        {status?.user_agreement_enabled ? (
          <a
            href='/user-agreement'
            className='hover:text-foreground underline-offset-4 hover:underline'
          >
            {t('User Agreement')}
          </a>
        ) : null}
        {status?.privacy_policy_enabled ? (
          <a
            href='/privacy-policy'
            className='hover:text-foreground underline-offset-4 hover:underline'
          >
            {t('Privacy Policy')}
          </a>
        ) : null}
      </div>
      {/* 内容列：@container/content 让页面里的 @md/content: 之类断点在没有控制台外壳时
          也有祖先容器可查；底部留出让页脚的位置（内容比视口高时整页滚动，页脚不再压住内容）。 */}
      <div className='@container/content container flex items-center pt-16 pb-14 sm:pt-0 sm:pb-16'>
        {/* 设计稿里卡宽 400px（容器 464 = 400 + 两侧 32 padding） */}
        <div
          className={cn(
            'mx-auto flex w-full flex-col justify-center space-y-2 px-4 py-8 sm:p-8',
            contentWidthClassName
          )}
        >
          {children}
        </div>
      </div>
    </div>
  )
}
