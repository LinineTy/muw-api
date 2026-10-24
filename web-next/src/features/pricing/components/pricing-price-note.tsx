// @muw-owned
import { Info } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { FILTER_ALL } from '../constants'

interface PricingPriceNoteProps {
  selectedGroup?: string
}

/**
 * 模型广场价格口径提示：默认展示的是不含分组倍率的基础定价，
 * 只有在筛选里指定了分组才按该分组的倍率折算。
 */
export function PricingPriceNote(props: PricingPriceNoteProps) {
  const { t } = useTranslation()
  const group = props.selectedGroup
  const hasGroup = Boolean(group) && group !== FILTER_ALL

  return (
    <p className='text-muted-foreground flex items-start gap-1.5 text-xs leading-relaxed'>
      <Info className='mt-0.5 size-3.5 shrink-0' />
      <span>
        {hasGroup
          ? t('Prices shown include the {{group}} group multiplier.', {
              group,
            })
          : t(
              'Prices shown are base list prices and exclude group multipliers. To see the rate applied to a specific group, select that group in the filter above.'
            )}
      </span>
    </p>
  )
}
