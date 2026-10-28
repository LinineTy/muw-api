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

import { resetUserSubscriptionWindow } from '../../api'
import { buildLimitRows, type WindowUsageRow } from '../../lib'
import type { AdminUserSubscriptionSummary } from '../../types'
import { useSubscriptions } from '../subscriptions-provider'

// 单条订阅的额度窗口弹窗：一次列全这个订阅的所有窗口（周期、已用/上限、下次重置），
// 每行一个重置入口。放在「所有订阅」页而不是用户抽屉里 —— 订阅页本来就是看订阅的地方，
// 行内挂一排重置按钮太占地方也容易误点。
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
        title={t('Reset quota window')}
        description={t(
          'Each window is metered on its own. Resetting clears the used amount of one window only and leaves the subscription ledger untouched.'
        )}
        footer={
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Close')}
          </Button>
        }
      >
        {rows.length === 0 ? (
          <p className='text-muted-foreground text-sm'>{t('Unlimited')}</p>
        ) : (
          <div className='space-y-1.5'>
            {rows.map((row) => (
              <div
                key={row.rowKey}
                className='flex items-center justify-between gap-3 rounded-md border px-3 py-2 text-sm'
              >
                <div className='min-w-0'>
                  <div className='truncate font-medium'>{row.label}</div>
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
                    <TooltipContent>{t('Reset this window')}</TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
            ))}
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
