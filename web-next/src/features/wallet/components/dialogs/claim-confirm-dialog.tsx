// @muw-owned
import { Loader2, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { useActivationPow } from '@/features/auth/activate/lib/use-activation-pow'
import { formatQuota } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { claimRedemption, getRedemptionChallenge } from '../../api'
import type { ClaimableRedemption } from '../../types'

type Phase = 'solving' | 'ready' | 'failed' | 'submitting'

type ClaimConfirmDialogProps = {
  item: ClaimableRedemption | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onClaimed: () => void
}

/** 从接口错误里取机器码（人机校验未通过时服务端用它区分"重算再试"与普通失败）。 */
function errorCodeOf(error: unknown): string {
  const typed = error as {
    response?: { data?: { code?: string } }
    code?: string
  }
  return typed?.response?.data?.code ?? typed?.code ?? ''
}

// 领取确认弹窗：打开即开始人机校验，校验通过后「确认领取」才可点。
// 校验关闭（服务端返回 enabled=false）时不显示校验区，直接可领。
export function ClaimConfirmDialog({
  item,
  open,
  onOpenChange,
  onClaimed,
}: ClaimConfirmDialogProps) {
  const { t } = useTranslation()
  const pow = useActivationPow()
  const solveRef = useRef(pow.solve)
  solveRef.current = pow.solve
  const cancelRef = useRef(pow.cancel)
  cancelRef.current = pow.cancel

  const [phase, setPhase] = useState<Phase>('solving')
  const [proof, setProof] = useState<{
    challengeId: string
    nonce: string
  } | null>(null)
  const runRef = useRef(0)

  const startVerification = useCallback(async () => {
    const runId = ++runRef.current
    setPhase('solving')
    setProof(null)
    try {
      const res = await getRedemptionChallenge()
      const data = res.data
      if (!data?.enabled || !data.challenge || !data.bits) {
        if (runId === runRef.current) {
          setPhase('ready')
        }
        return
      }
      const nonce = await solveRef.current(data.challenge, data.bits)
      if (runId !== runRef.current) {
        return
      }
      setProof({ challengeId: data.challenge_id ?? '', nonce })
      setPhase('ready')
    } catch (error) {
      if (runId === runRef.current) {
        setPhase('failed')
        if (process.env.NODE_ENV !== 'production') {
          console.warn('redemption challenge failed', error)
        }
      }
    }
  }, [])

  useEffect(() => {
    if (open) {
      void startVerification()
      return
    }
    runRef.current += 1
    cancelRef.current()
    setPhase('solving')
    setProof(null)
  }, [open, startVerification])

  const close = () => onOpenChange(false)

  const submit = async () => {
    if (!item) {
      return
    }
    setPhase('submitting')
    try {
      const res = await claimRedemption(item.id, {
        challenge_id: proof?.challengeId,
        nonce: proof?.nonce,
      })
      if (res.success === false) {
        handleServerError(res, t('Redemption failed'))
        close()
        return
      }
      toast.success(
        t('Redemption successful! Added: {{quota}}', {
          quota: formatQuota(res.data ?? 0),
        })
      )
      onClaimed()
      close()
    } catch (error) {
      const code = errorCodeOf(error)
      if (
        code === 'REDEMPTION_VERIFICATION_REQUIRED' ||
        code === 'REDEMPTION_VERIFICATION_FAILED'
      ) {
        // 凭据过期/被用掉：重新取挑战再试一次，不必让用户自己重开弹窗。
        void startVerification()
        return
      }
      handleServerError(error, t('Redemption failed'))
      close()
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('Confirm claim')}
      contentClassName='max-sm:w-[calc(100vw-1.5rem)] sm:max-w-md'
      footerClassName='grid grid-cols-2 gap-2 sm:flex'
      contentHeight='auto'
      footer={
        <>
          <Button
            variant='outline'
            onClick={close}
            disabled={phase === 'submitting'}
          >
            {t('Cancel')}
          </Button>
          {phase === 'failed' ? (
            <Button onClick={() => void startVerification()}>
              {t('Retry')}
            </Button>
          ) : (
            <Button onClick={() => void submit()} disabled={phase !== 'ready'}>
              {phase === 'submitting' && (
                <Loader2 className='mr-2 h-4 w-4 animate-spin' />
              )}
              {t('Confirm claim')}
            </Button>
          )}
        </>
      }
    >
      {item && (
        <div className='space-y-4 py-2'>
          <div className='space-y-1'>
            <div className='text-base font-medium'>{item.name}</div>
            {item.remark && (
              <p className='text-muted-foreground text-sm whitespace-pre-wrap'>
                {item.remark}
              </p>
            )}
          </div>

          <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1 text-xs'>
            <span className='text-foreground font-medium'>
              {formatQuota(item.quota)}
            </span>
            {!item.exclusive && item.remaining > 0 && (
              <span>· {t('{{count}} left', { count: item.remaining })}</span>
            )}
            {item.expired_time > 0 && (
              <span>
                · {t('Expires')}{' '}
                {new Date(item.expired_time * 1000).toLocaleDateString()}
              </span>
            )}
          </div>

          <div className='flex items-center gap-2 text-sm'>
            {phase === 'solving' && (
              <>
                <Loader2 className='text-muted-foreground h-4 w-4 animate-spin' />
                <span className='text-muted-foreground'>{t('Verifying…')}</span>
              </>
            )}
            {phase === 'ready' && (
              <>
                <ShieldCheck className='text-primary h-4 w-4' />
                <span className='text-muted-foreground'>
                  {t('Verification passed')}
                </span>
              </>
            )}
            {phase === 'failed' && (
              <>
                <ShieldAlert className='text-destructive h-4 w-4' />
                <span className='text-muted-foreground'>
                  {t('Verification failed. Click retry.')}
                </span>
              </>
            )}
          </div>
        </div>
      )}
    </Dialog>
  )
}
