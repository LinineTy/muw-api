// @muw-owned
import { useTranslation } from 'react-i18next'

import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

/**
 * 错误分类标签：把窗口内的失败按责任方摆成一行计数（上游 / 请求侧 / 审核）。
 * 全部计数为 0 时不渲染 —— 卡片与渠道块共用，口径来自后端下发的三个计数。
 * ⚠️ 计数不含渠道身份，普通用户视角同样可见（是否给普通用户看由产品决定）。
 */
export function ErrorKindTags({
  upstream,
  client,
  moderation,
  className,
}: {
  upstream?: number
  client?: number
  moderation?: number
  className?: string
}) {
  const { t } = useTranslation()
  const items = [
    {
      count: upstream ?? 0,
      label: t('Upstream error'),
      tone: 'text-destructive',
    },
    {
      count: client ?? 0,
      label: t('Bad request (client)'),
      tone: 'text-warning',
    },
    {
      count: moderation ?? 0,
      label: t('Content moderation'),
      tone: 'text-success',
    },
  ].filter((item) => item.count > 0)

  if (items.length === 0) return null

  return (
    <div className={cn('flex flex-wrap items-center gap-1.5', className)}>
      {items.map((item) => (
        <span
          key={item.label}
          className={cn(
            'bg-muted/60 rounded-md px-1.5 py-0.5 font-mono text-[10px] leading-none',
            item.tone
          )}
        >
          ×{formatNumber(item.count)} {item.label}
        </span>
      ))}
    </div>
  )
}
