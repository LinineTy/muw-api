// @muw-owned
import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import { resetUserSubscriptionWindow } from '../../api'
import { buildLimitRows, type WindowUsageRow } from '../../lib'
import type { AdminUserSubscriptionSummary } from '../../types'
import { useSubscriptions } from '../subscriptions-provider'

// 用量级着色与订阅表里的胶囊一致（正常档是中性色，不是品牌色 —— 品牌色在本主题是
// 红色，用满之前就发红会和「已超限」混淆）。
function usageBarTone(pct: number) {
  if (pct >= 90) return 'bg-destructive'
  if (pct >= 70) return 'bg-warning'
  return 'bg-foreground/35'
}

// 单条订阅的额度窗口弹窗：列全这个订阅的窗口（周期、已用/上限、用量条、是否封顶），
// 每行一个重置入口。窄弹窗 + 逐行条状用量 —— 订阅页本来就是看订阅的地方，行内挂一排
// 按钮既占地方又容易误点。
export function SubscriptionWindowResetDialog({
  open,
  onOpenChange,
  summary,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  summary: AdminUserSubscriptionSummary
}) {
  const { t } = useTranslation()
  const { triggerRefresh } = useSubscriptions()
  const [target, setTarget] = useState<WindowUsageRow | null>(null)
  const [resetting, setResetting] = useState(false)

  const { subscription, plan } = summary
  const rows = buildLimitRows({ subscription, plan }, t)
  const isActive =
    subscription.status === 'active' &&
    subscription.end_time * 1000 > Date.now()

  const handleConfirm = async () => {
    if (!target) return
    setResetting(true)
    try {
      const res = await resetUserSubscriptionWindow(
        subscription.id,
        target.index
      )
      if (res.success) {
        toast.success(t('Window reset'))
        triggerRefresh()
        setTarget(null)
      } else {
        toast.error(res.message || t('Request failed'))
      }
    } catch {
      toast.error(t('Operation failed'))
    } finally {
      setResetting(false)
    }
  }

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        contentClassName='sm:max-w-md'
        title={t('Reset quota window')}
        description={t('Reset one window at a time.')}
      >
        {rows.length === 0 ? (
          <p className='text-muted-foreground text-sm'>{t('Unlimited')}</p>
        ) : (
          <div className='space-y-2'>
            {rows.map((row) => {
              const pct =
                row.total > 0
                  ? Math.min(100, Math.round((row.used / row.total) * 100))
                  : 0
              return (
                <div
                  key={row.rowKey}
                  className='hover:bg-accent/40 rounded-lg border px-3 py-2.5 transition-colors'
                >
                  <div className='flex items-center justify-between gap-3'>
                    <div className='min-w-0'>
                      <div className='truncate text-sm font-medium'>
                        {row.label}
                      </div>
                      <div className='text-muted-foreground text-xs tabular-nums'>
                        {formatQuota(row.used)} / {formatQuota(row.total)}
                        {row.noReset
                          ? ` · ${t('No further reset this period')}`
                          : ''}
                      </div>
                    </div>
                    <TooltipProvider delay={100}>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <Button
                              variant='ghost'
                              size='icon-sm'
                              disabled={!isActive || row.total <= 0}
                              onClick={() => setTarget(row)}
                              aria-label={t('Reset this window')}
                            />
                          }
                        >
                          <RefreshCw size={14} />
                        </TooltipTrigger>
                        <TooltipContent>
                          {t('Reset this window')}
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  </div>
                  <div className='bg-muted mt-2 h-1 overflow-hidden rounded-full'>
                    <div
                      className={cn('h-full rounded-full', usageBarTone(pct))}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </Dialog>

      {target && (
        <ConfirmDialog
          open
          onOpenChange={(v) => !v && setTarget(null)}
          title={t('Reset window')}
          desc={
            target.isCap
              ? t(
                  'Resetting the total cap window hands out a new period allowance immediately — treat it as a grant, not a refund.'
                )
              : t(
                  'Resetting clears the used amount of this window and starts a fresh cycle from now. Continue?'
                )
          }
          confirmText={t('Reset window')}
          handleConfirm={handleConfirm}
          isLoading={resetting}
        />
      )}
    </>
  )
}
