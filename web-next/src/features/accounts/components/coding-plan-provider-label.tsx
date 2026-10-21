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
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { codingPlanProviderOption } from '@/features/channels/constants'
import { cn } from '@/lib/utils'

/**
 * 编码套餐厂商名 + 版别标签。
 *
 * 版别（国内 / 国际 / 免费版）不再拼进名字用「·」串起来 —— 名字只放厂商，版别单独渲成
 * 小标签，国内外两个 provider 值因此一眼可分。
 */
export function CodingPlanProviderLabel({
  provider,
  className,
}: {
  provider: string | null | undefined
  className?: string
}) {
  const { t } = useTranslation()
  const option = codingPlanProviderOption(provider)
  if (!option) {
    return <span className={cn('truncate', className)}>{provider ?? ''}</span>
  }
  return (
    <span className={cn('flex min-w-0 items-center gap-1.5', className)}>
      <span className='truncate'>{t(option.label)}</span>
      {option.tag ? (
        <Badge
          variant='secondary'
          className='h-4 shrink-0 px-1.5 text-[10px] font-normal'
        >
          {t(option.tag)}
        </Badge>
      ) : null}
    </span>
  )
}
