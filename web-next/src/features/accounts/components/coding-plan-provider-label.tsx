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
import {
  codingPlanProviderOption,
  type CodingPlanProviderOption,
} from '@/features/channels/constants'
import { cn } from '@/lib/utils'

/**
 * 版别/来源标签。默认是静态徽标；flow 的那一档（自家站）套一层流动描边 ——
 * 与渠道类型卡上「灵活接入」同款（`.auto-group-flow-border`，conic-gradient 绕圈，
 * reduced-motion 下自动退化成静态底色）。
 */
function ProviderTag({ option }: { option: CodingPlanProviderOption }) {
  const { t } = useTranslation()
  const label = t(option.tag ?? '')
  if (!option.flow) {
    return (
      <Badge
        variant='secondary'
        className='h-4 shrink-0 px-1.5 text-[10px] font-normal'
      >
        {label}
      </Badge>
    )
  }
  return (
    <span className='bg-primary/10 text-primary relative inline-flex h-4 shrink-0 items-center rounded-full px-1.5 text-[10px] font-normal whitespace-nowrap'>
      {label}
      <span
        aria-hidden='true'
        className='auto-group-flow-border pointer-events-none absolute -inset-px rounded-full'
      />
    </span>
  )
}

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
      {option.tag ? <ProviderTag option={option} /> : null}
    </span>
  )
}
