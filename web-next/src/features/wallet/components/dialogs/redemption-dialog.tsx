// @muw-owned
import { ExternalLink, Loader2 } from 'lucide-react'
import { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { formatQuota } from '@/lib/format'

import type { ClaimableRedemption } from '../../types'

interface RedemptionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onRedeem: (code: string) => Promise<boolean>
  redeeming: boolean
  topupLink?: string
  /** 可领取的兑换码：专属码 + 已上架陈列的公开码。 */
  claimable: ClaimableRedemption[]
  claimableLoading: boolean
  onClaim: (item: ClaimableRedemption) => void
}

// 兑换码弹窗：由余额卡右上角「兑换码」按钮打开，替代原充值表单内联兑换区。
export function RedemptionDialog({
  open,
  onOpenChange,
  onRedeem,
  redeeming,
  topupLink,
  claimable,
  claimableLoading,
  onClaim,
}: RedemptionDialogProps) {
  const { t } = useTranslation()
  const [code, setCode] = useState('')

  useEffect(() => {
    if (open) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setCode('')
    }
  }, [open])

  const handleConfirm = async () => {
    const success = await onRedeem(code)
    if (success) {
      onOpenChange(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('Redeem Code')}
      description={t('Enter your redemption code')}
      contentClassName='max-sm:w-[calc(100vw-1.5rem)] sm:max-w-lg'
      titleClassName='text-xl font-semibold'
      footerClassName='grid grid-cols-2 gap-2 sm:flex'
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => onOpenChange(false)}
            disabled={redeeming}
          >
            {t('Cancel')}
          </Button>
          <Button onClick={handleConfirm} disabled={redeeming || !code.trim()}>
            {redeeming && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {t('Redeem')}
          </Button>
        </>
      }
    >
      <div className='space-y-4 py-3 sm:space-y-6 sm:py-4'>
        <div className='space-y-2'>
          <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
            {t('Available to claim')}
          </Label>
          {claimableLoading ? (
            <div className='text-muted-foreground flex items-center gap-2 text-xs'>
              <Loader2 className='h-3.5 w-3.5 animate-spin' />
              {t('Loading…')}
            </div>
          ) : claimable.length === 0 ? (
            <p className='text-muted-foreground text-xs'>
              {t('No redemption codes to claim')}
            </p>
          ) : (
            <div className='max-h-[38vh] space-y-2 overflow-y-auto pr-1'>
              {claimable.map((item) => (
                <div
                  key={item.id}
                  className='flex items-start gap-3 rounded-lg border p-3'
                >
                  <div className='min-w-0 flex-1 space-y-1'>
                    <div className='truncate text-sm font-medium'>
                      {item.name}
                    </div>
                    {item.remark && (
                      <p className='text-muted-foreground line-clamp-2 text-xs whitespace-pre-wrap'>
                        {item.remark}
                      </p>
                    )}
                    <div className='text-muted-foreground flex flex-wrap items-center gap-x-1.5 text-[11px]'>
                      <span className='text-foreground font-medium'>
                        {formatQuota(item.quota)}
                      </span>
                      {!item.exclusive && (
                        <span>
                          · {t('{{count}} left', { count: item.remaining })}
                        </span>
                      )}
                      {item.expired_time > 0 && (
                        <span>
                          · {t('Expires')}{' '}
                          {new Date(
                            item.expired_time * 1000
                          ).toLocaleDateString()}
                        </span>
                      )}
                    </div>
                  </div>
                  <Button size='sm' onClick={() => onClaim(item)}>
                    {t('Claim')}
                  </Button>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className='space-y-2'>
          <Label
            htmlFor='redemption-code-input'
            className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
          >
            {t('Redemption Code')}
          </Label>
          <Input
            id='redemption-code-input'
            value={code}
            onChange={(e) => setCode(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void handleConfirm()
            }}
            placeholder={t('Enter your redemption code')}
            className='h-9 font-mono'
          />
        </div>
        {topupLink && (
          <p className='text-muted-foreground text-xs'>
            {t('Need a redemption code?')}{' '}
            <a
              href={topupLink}
              target='_blank'
              rel='noopener noreferrer'
              className='inline-flex items-center gap-1 underline-offset-4 hover:underline'
            >
              {t('Get one here')}
              <ExternalLink className='h-3 w-3' />
            </a>
          </p>
        )}
      </div>
    </Dialog>
  )
}
