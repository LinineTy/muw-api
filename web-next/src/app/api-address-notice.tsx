// @muw-owned

import { Copy, KeyRound } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useStatus } from '@/hooks/use-status'
import { personalApiUrls } from '@/lib/api-address'
import {
  ackAddress,
  addressFingerprint,
  shouldShowAddressNotice,
} from '@/lib/api-address-ack'
import { copyToClipboard } from '@/lib/copy-to-clipboard'
import { useAuthStore } from '@/stores/auth-store'

/**
 * 进桌面壳时提示本账号的专属 API 地址。
 *
 * 分域之后模型接口只认 <前缀>.<母域>，面板域名不再提供调用入口；地址又不在用户
 * 脑子里（重启浏览器、换设备都可能忘），所以用一次弹窗交代清楚。
 *
 * 频率：确认或关闭后当天不再弹，第二天再提示一次（手快直接点掉不会永久错过），
 * 勾「不再提示」才永久记住；地址真的变了会立刻重提。永久入口在首页 API 信息卡
 * 与 API 密钥页。
 */
export function ApiAddressNoticeDialog() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { status } = useStatus()
  const [open, setOpen] = useState(false)
  const [hideForever, setHideForever] = useState(false)

  const urls = useMemo(() => personalApiUrls(user), [user])
  const fingerprint = addressFingerprint(urls)
  // 确认状态按账号存：同一台浏览器换号登录时互不影响。
  const scope = user?.id ? String(user.id) : ''

  useEffect(() => {
    if (!status || urls.length === 0 || !scope) return
    if (!shouldShowAddressNotice(scope, fingerprint)) return
    setOpen(true)
  }, [status, fingerprint, scope, urls.length])

  if (urls.length === 0) return null

  const acknowledge = () => {
    if (scope && fingerprint) ackAddress(scope, fingerprint, hideForever)
  }
  const handleConfirm = () => {
    acknowledge()
    setOpen(false)
  }

  const handleCopy = async (url: string) => {
    const copied = await copyToClipboard(`${url}/v1`)
    if (copied) toast.success(t('Copied'))
    else toast.error(t('Copy failed'))
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) acknowledge()
        setOpen(next)
      }}
    >
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle className='flex items-center gap-2'>
            <KeyRound className='size-4' />
            {t('Your dedicated API address')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Model requests are served only from this address. Use a key of this account.'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='space-y-2'>
          {urls.map((url, index) => (
            <div
              key={url}
              className='flex items-center gap-2 rounded-md border px-3 py-2'
            >
              <div className='min-w-0 flex-1'>
                <p className='text-muted-foreground text-xs'>
                  {index === 0
                    ? t('Your API address')
                    : t('Backup API address')}
                </p>
                <p className='font-mono text-sm break-all'>{url}</p>
              </div>
              <Button
                type='button'
                size='icon'
                variant='ghost'
                aria-label={`${t('Copy API URL')}: ${url}`}
                onClick={() => void handleCopy(url)}
              >
                <Copy className='size-4' />
              </Button>
            </div>
          ))}
        </div>

        <DialogFooter className='flex-row items-center justify-between gap-2 sm:justify-between'>
          <label className='flex items-center gap-2 text-sm'>
            <Checkbox
              checked={hideForever}
              onCheckedChange={(checked) => setHideForever(checked === true)}
            />
            {t("Don't show again")}
          </label>
          <Button onClick={handleConfirm}>{t('Got it')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
