// @muw-owned
import { QRCodeSVG } from 'qrcode.react'
import { Loader2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'

import type { AlipayQrPayment } from '../../types'

interface AlipayQrDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  qrPayment: AlipayQrPayment | null
  onCheckStatus: (tradeNo: string) => Promise<boolean>
  onPaid: () => void
}

const POLL_INTERVAL_MS = 3000

export function AlipayQrDialog({
  open,
  onOpenChange,
  qrPayment,
  onCheckStatus,
  onPaid,
}: AlipayQrDialogProps) {
  const { t } = useTranslation()
  const [checking, setChecking] = useState(false)
  const [remaining, setRemaining] = useState(0)
  // 轮询与倒计时都靠 ref 拿最新回调，避免 effect 因依赖变化反复重建定时器。
  const onPaidRef = useRef(onPaid)
  onPaidRef.current = onPaid
  const onCheckStatusRef = useRef(onCheckStatus)
  onCheckStatusRef.current = onCheckStatus

  const tradeNo = qrPayment?.tradeNo ?? ''
  const expiresIn = qrPayment?.expiresIn ?? 0

  useEffect(() => {
    if (!open || !tradeNo) return
    setRemaining(expiresIn)
    let done = false

    const timer = window.setInterval(() => {
      setRemaining((value) => (value > 0 ? value - 1 : 0))
    }, 1000)

    const poll = async () => {
      if (done) return
      try {
        const paid = await onCheckStatusRef.current(tradeNo)
        if (paid && !done) {
          done = true
          window.clearInterval(pollTimer)
          onPaidRef.current()
        }
      } catch {
        // 轮询失败不打扰用户，下一轮继续
      }
    }

    const pollTimer = window.setInterval(poll, POLL_INTERVAL_MS)
    const firstPoll = window.setTimeout(poll, 1500)

    return () => {
      done = true
      window.clearInterval(timer)
      window.clearInterval(pollTimer)
      window.clearTimeout(firstPoll)
    }
  }, [open, tradeNo, expiresIn])

  const handleCheckNow = async () => {
    if (!tradeNo) return
    setChecking(true)
    try {
      if (await onCheckStatus(tradeNo)) {
        onPaid()
      }
    } finally {
      setChecking(false)
    }
  }

  const minutes = Math.floor(remaining / 60)
  const seconds = remaining % 60
  const expired = remaining <= 0

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('Pay with Alipay')}
      description={t('Scan the QR code with the Alipay app to finish the top-up')}
      contentClassName='sm:max-w-sm'
      footer={
        <Button
          variant='outline'
          onClick={handleCheckNow}
          disabled={checking || !tradeNo}
        >
          {checking && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
          {t('I have paid')}
        </Button>
      }
    >
      <div className='flex flex-col items-center gap-4 py-2'>
        {qrPayment && !expired ? (
          <>
            <div className='flex justify-center rounded-lg bg-white p-4'>
              <QRCodeSVG value={qrPayment.qrCode} size={200} />
            </div>
            <p className='text-muted-foreground text-sm'>
              {t('Waiting for payment confirmation')}
              {' · '}
              {minutes}:{seconds.toString().padStart(2, '0')}
            </p>
          </>
        ) : (
          <p className='text-muted-foreground py-8 text-center text-sm'>
            {t('The QR code has expired. Please create a new order.')}
          </p>
        )}
      </div>
    </Dialog>
  )
}
