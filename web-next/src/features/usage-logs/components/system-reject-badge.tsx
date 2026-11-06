// @muw-owned
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import {
  SYSTEM_REJECT_LABEL_KEY,
  type SystemRejectKind,
} from '../lib/system-reject'

/** 日志列表里的「系统拦截」小标：不同底色，悬停说明是限速、自动禁用还是上下文超长。 */
export function SystemRejectBadge({ kind }: { kind: SystemRejectKind }) {
  const { t } = useTranslation()
  return (
    <TooltipProvider delay={100}>
      <Tooltip>
        <TooltipTrigger
          render={
            <Badge
              variant='warning'
              className='h-4 shrink-0 rounded px-1 text-[10px] leading-4'
            />
          }
        >
          {t('System block')}
        </TooltipTrigger>
        <TooltipContent side='top'>
          {t(SYSTEM_REJECT_LABEL_KEY[kind])}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  )
}
