// @muw-owned
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatNumber } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { aggregateModel } from '../lib/aggregate'
import type { ModelHealthRow } from '../types'
import { ChannelBlock } from './channel-block'
import { ModelOverview } from './model-overview'

/**
 * 渠道明细弹窗：一个模型下所有渠道的明细，点渠道行可展开原始探测记录。
 *
 * 排序把「有问题的」排前面（成功率升序）—— 打开弹窗第一眼看的就是要处理的渠道；
 * 成功率相同再按测试次数多的在前（样本更可信）。
 */
export function ChannelsDialog({
  modelName,
  rows,
  open,
  onOpenChange,
  days,
}: {
  modelName: string
  rows: ModelHealthRow[]
  open: boolean
  onOpenChange: (open: boolean) => void
  days: number
}) {
  const { t } = useTranslation()
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = Boolean(userRole && userRole >= ROLE.ADMIN)
  const summary = useMemo(() => aggregateModel(rows), [rows])
  const sorted = useMemo(
    () =>
      [...rows].sort(
        (a, b) =>
          a.success_rate - b.success_rate || b.test_count - a.test_count
      ),
    [rows]
  )

  const facts = [
    t('{{n}} channels', { n: formatNumber(summary.channelCount) }),
    `${t('Test count')} ${formatNumber(summary.testCount)}`,
    `${t('Success rate')} ${summary.successRate.toFixed(1)}%`,
  ]
  if (isAdmin) {
    facts.push(`${t('Average latency')} ${summary.avgResponseTime}ms`)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {/* 点卡片任意处都会打开这个弹窗，所以点击不能穿透到卡片本身（弹窗在 portal 外，
          这里 stopPropagation 只是为了移动端抽屉式事件链的安全） */}
      <DialogContent
        className='sm:max-w-2xl'
        onClick={(event) => event.stopPropagation()}
      >
        <DialogHeader className='min-w-0'>
          <DialogTitle className='min-w-0 truncate font-mono text-sm'>
            {modelName}
          </DialogTitle>
          <DialogDescription className='text-[11px]'>
            {facts.join(' · ')}
          </DialogDescription>
        </DialogHeader>
        <div className='max-h-[65vh] overflow-y-auto pr-1'>
          {/* 顶部模型级概览：原来只有渠道行太素，先把"这个模型整体怎么样"摆在前面，
              下面的渠道块才是"谁拖的后腿"。 */}
          <div className='mb-3'>
            <ModelOverview modelName={modelName} days={days} isAdmin={isAdmin} />
          </div>
          {sorted.map((row) => (
            <ChannelBlock key={row.channel_id} row={row} isAdmin={isAdmin} />
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
