// @muw-owned
import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

type ToolbarRefreshButtonProps = {
  /** 拉取中时图标转起来。传查询的 `isFetching`。 */
  loading?: boolean
  onClick: () => void
}

/** 表格工具栏里的刷新按钮，放在视图切换器旁边的 `preActions` 里。 */
export function ToolbarRefreshButton(props: ToolbarRefreshButtonProps) {
  const { t } = useTranslation()

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button
            variant='ghost'
            size='icon'
            onClick={props.onClick}
            aria-label={t('Refresh')}
            aria-busy={props.loading}
            className='text-muted-foreground hover:text-foreground size-8'
          />
        }
      >
        <RefreshCw className={cn(props.loading && 'animate-spin')} />
      </TooltipTrigger>
      <TooltipContent>{t('Refresh')}</TooltipContent>
    </Tooltip>
  )
}
