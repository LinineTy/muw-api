// @muw-owned
import type { LucideIcon } from 'lucide-react'

import { textColorMap, type StatusVariant } from '@/components/status-badge'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

// 订阅卡片右侧的小状态徽标（已停售/不允许续费/优先/到期取消）：圆形图标 + 悬停说明。
// 只占 20px，用来在不撑宽卡片的前提下一眼看出状态。
export function BadgeChip({
  icon: Icon,
  label,
  variant,
}: {
  icon: LucideIcon
  label: string
  variant: StatusVariant
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span
            className={cn(
              'inline-flex size-5 cursor-help items-center justify-center rounded-full bg-muted',
              textColorMap[variant]
            )}
          />
        }
      >
        <Icon className='size-3.5' aria-hidden='true' />
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}
