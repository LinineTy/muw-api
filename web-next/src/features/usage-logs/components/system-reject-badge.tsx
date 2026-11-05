// @muw-owned
import { useTranslation } from 'react-i18next'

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
            <span className='inline-flex shrink-0 items-center rounded border border-amber-500/40 bg-amber-500/10 px-1 text-[10px] leading-4 text-amber-700 dark:text-amber-400' />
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
