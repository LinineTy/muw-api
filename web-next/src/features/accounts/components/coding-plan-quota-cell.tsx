/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronRight, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { codingPlanProviderText } from '@/features/channels/constants'

import { CodingPlanProviderLabel } from './coding-plan-provider-label'
import { formatWindowDuration } from '@/features/subscriptions/lib/format'
import {
  formatPercent,
  formatQuota,
  formatTimestampToDate,
} from '@/lib/format'
import { cn } from '@/lib/utils'

import { getAccountCodingPlanQuota, resetAccountCodingPlanCard } from '../api'
import { isCodingPlanMonitored, QUOTA_REFRESH_MS } from '../constants'
import type {
  Account,
  AccountCodingPlanExtra,
  AccountCodingPlanResetCard,
  AccountCodingPlanResets,
  AccountCodingPlanTier,
} from '../types'

// 进度条宽度：表格单元格（窄）里靠外层的最小轨道撑住，卡片里随列宽拉伸成左右多列。
const TIER_ROW_CLASS = 'flex items-center gap-1.5'
const TIER_GRID_CLASS =
  'grid grid-cols-[repeat(auto-fit,minmax(8rem,1fr))] gap-x-4 gap-y-1.5'

function providerLabel(
  provider: string | null | undefined,
  t: (key: string) => string
): string {
  return codingPlanProviderText(provider, t)
}

/**
 * 窗口短名：5h / Weekly / Monthly / Daily；自家站的窗口个数与时长由套餐自定义，
 * 名字按时长现拼并按语言渲染（6 小时 / 1 周 / 12 个月），不把 6h 这种缩写丢给用户。
 */
function tierLabel(
  name: string,
  t: TFunction,
  window?: AccountCodingPlanTier
): string {
  if (name === 'five_hour') return t('5h')
  if (name === 'weekly_limit') return t('Weekly')
  if (name === 'monthly_limit') return t('Monthly')
  if (name === 'daily_limit') return t('Daily')
  if (window?.window_unit === 'period') return t('Current period cap')
  if (window?.is_cap) return t('Total cap')
  if (window?.window_unit) {
    const label = formatWindowDuration(
      { unit: window.window_unit, value: window.window_value },
      t
    )
    if (label) return label
  }
  return name.replaceAll('_', ' ').replaceAll(/\b\w/g, (ch) => ch.toUpperCase())
}

/**
 * 额度数值：厂商给的本来就是钱/credits，原样显示；自有站给的是站点原始 quota 计数
 * （10000000 这种），必须按站点口径折成金额 —— 否则和站内余额、订单金额对不上。
 */
function formatTierAmount(
  value: number | null | undefined,
  tier: AccountCodingPlanTier
): string {
  if (value == null || Number.isNaN(value)) return '—'
  if (tier.quota_units) return formatQuota(value)
  return Number.isInteger(value) ? String(value) : value.toFixed(2)
}

/** 余量越低越红：≤10% 红、≤30% 琥珀，其余绿。 */
function remainingToneClass(remaining: number): string {
  if (remaining <= 10) return 'bg-destructive'
  if (remaining <= 30) return 'bg-warning'
  return 'bg-emerald-500'
}

function remainingTextClass(remaining: number): string {
  if (remaining <= 10) return 'text-destructive'
  if (remaining <= 30) return 'text-amber-600 dark:text-amber-400'
  return 'text-muted-foreground'
}

// 厂商给的原始额度数值：整数照原样（Kimi 的 1000/600 仍是 1000/600，不加千分位），
// 小数保留两位——credits 类厂商（Command Code）的额度本身就是小数（13.93）。
function formatAmount(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) return '—'
  return Number.isInteger(value) ? String(value) : value.toFixed(2)
}

// 厂商给的是 ISO 字符串；统一走全局日期写法（YYYY-MM-DD HH:mm:ss），
// 别用 toLocaleString —— 那会跟着浏览器默认语言变（中文界面里出现 9/13/2026, 3:00:00 PM）。
function formatResetsAt(resetsAt: string | null | undefined): string {
  if (!resetsAt) return '—'
  const ms = new Date(resetsAt).getTime()
  if (Number.isNaN(ms)) return resetsAt
  return formatTimestampToDate(ms, 'milliseconds')
}

/** 余量条：填的是**剩余**量（与右边的百分比同口径）。 */
function QuotaBar({
  remaining,
  className,
}: {
  remaining: number
  className?: string
}) {
  return (
    <div
      className={cn(
        'bg-muted h-1.5 min-w-12 overflow-hidden rounded-full',
        className
      )}
    >
      <div
        className={cn('h-full rounded-full', remainingToneClass(remaining))}
        style={{ width: `${remaining}%` }}
      />
    </div>
  )
}

/**
 * 单元格里的一行：窗口短名 + 余量条 + 剩余百分比，**整行可点** —— 点开列出全部窗口的
 * 居中弹窗（手机上没法悬停，`title` 只在桌面有效；而周限/月限这类窗口一多，单元格里
 * 也塞不下文字。2026-09-13定：点条条开居中弹窗，里面所有数据条都在）。
 */
function QuotaTierRow({
  tier,
  onOpen,
}: {
  tier: AccountCodingPlanTier
  onOpen: () => void
}) {
  const { t } = useTranslation()
  const used = Math.max(0, Math.min(100, tier.utilization))
  const remaining = 100 - used
  const label = tierLabel(tier.name, t, tier)
  let title = t('Used {{pct}}%', { pct: formatPercent(used) })
  if (tier.is_cap) {
    title = `${title} · ${t('Total cap')}`
  } else if (tier.resets_at) {
    title = `${title} · ${t('Reset')} ${formatResetsAt(tier.resets_at)}`
  }

  return (
    <button
      type='button'
      onClick={onOpen}
      title={title}
      aria-label={`${label} · ${t('Remaining')} ${formatPercent(remaining)} · ${title}`}
      className={cn(
        TIER_ROW_CLASS,
        'hover:surface-tint-60 focus-visible:ring-ring/50 w-full cursor-pointer rounded-sm px-0.5 text-left focus-visible:ring-2 focus-visible:outline-hidden'
      )}
    >
      <span className='text-muted-foreground min-w-8 shrink-0 text-[11px] whitespace-nowrap'>
        {label}
      </span>
      <QuotaBar remaining={remaining} className='flex-1' />
      <span
        className={cn(
          'shrink-0 font-mono text-[11px] tabular-nums',
          remainingTextClass(remaining)
        )}
      >
        {formatPercent(remaining)}
      </span>
    </button>
  )
}

/** 弹窗里的一行：窗口名 + 余量条 + 已使用 + **完整重置时间**（厂商给了原始数值就再补一行）。 */
function QuotaTierDetail({ tier }: { tier: AccountCodingPlanTier }) {
  const { t } = useTranslation()
  const used = Math.max(0, Math.min(100, tier.utilization))
  const remaining = 100 - used
  const hasRawValues = tier.limit != null || tier.remaining != null

  return (
    <div className='flex flex-col gap-1.5'>
      <div className='flex items-center justify-between gap-3'>
        <span className='text-sm font-medium'>{tierLabel(tier.name, t, tier)}</span>
        <span
          className={cn(
            'font-mono text-sm tabular-nums',
            remainingTextClass(remaining)
          )}
        >
          {formatPercent(remaining)}
        </span>
      </div>
      <QuotaBar remaining={remaining} className='h-2' />
      <div className='text-muted-foreground text-xs'>
        {t('Used')} {formatPercent(used)}
      </div>
      {tier.is_cap ? null : (
        <div className='text-muted-foreground text-xs'>
          {t('Reset')} {formatResetsAt(tier.resets_at)}
        </div>
      )}
      {hasRawValues ? (
        <div className='text-muted-foreground text-xs'>
          {t('Total')} {formatTierAmount(tier.limit, tier)} ·{' '}
          {t('Remaining')} {formatTierAmount(tier.remaining, tier)}
        </div>
      ) : null}
    </div>
  )
}

/**
 * 窗口外的额外额度（如 Command Code 的额外购买/赠送 credits）：不受任何滚动窗口限制，
 * 只报剩余数值，画成进度条没有意义 —— 所以单独一行文字，不用条。
 */
function ExtraCreditsLine({
  extra,
  className,
}: {
  extra: AccountCodingPlanExtra
  className?: string
}) {
  const { t } = useTranslation()
  const purchased = extra.purchased ?? 0
  const free = extra.free ?? 0
  const total = purchased + free
  if (total <= 0) return null

  return (
    <div
      className={cn(
        'text-muted-foreground text-xs whitespace-nowrap',
        className
      )}
    >
      {t('Extra credits')}{' '}
      <span className='font-mono tabular-nums'>{formatAmount(total)}</span>
      {purchased > 0 && free > 0 ? (
        <span className='opacity-80'>
          {' · '}
          {t('Purchased')} {formatAmount(purchased)}
          {' · '}
          {t('Free credits')} {formatAmount(free)}
        </span>
      ) : null}
    </div>
  )
}

/**
 * 重置卡：智谱 GLM 的「额度回满」卡（5 小时档 / 周档各一种）。
 *
 * 2026-10-22 晚：这一块从单元格挪进「编码套餐余量」弹窗 —— 表格里只留进度条，
 * 张数、最近到期、「用一张」都在弹窗里看，点开才看得到。
 *
 * 张数照厂商持仓显示（0 张也显示，否则「有没有卡」这件事就看不见了）；「用一张」是
 * **不可逆的花费** —— 先弹确认框写明哪一档、最近一张哪天过期，确认后才发请求。
 * 后端不信任前端：它会先用同一个 key 重新拉一次持仓、按记录 id 命中才动手。
 */
function ResetCardsSection({
  resets,
  onUse,
}: {
  resets: AccountCodingPlanResets
  onUse: (pending: {
    type: 'five_hour' | 'week'
    card: AccountCodingPlanResetCard
  }) => void
}) {
  const { t } = useTranslation()
  // 每张卡的有效期**各自独立**（官方持仓就是一张一条），所以这里按张列出来，
  // 不再合成「×3 + 最近到期」。后端已按过期时间升序给，前端再兜一层：
  // 面板里从上到下 == 快到期的在前 == 第一张就是标「优先级」的那张。
  const byExpiry = (cards: AccountCodingPlanResetCard[]) =>
    [...cards].sort((a, b) => {
      if (a.expires_at < b.expires_at) return -1
      if (a.expires_at > b.expires_at) return 1
      return 0
    })
  const groups = [
    {
      type: 'five_hour' as const,
      label: t('5h'),
      cards: byExpiry(resets.five_hour ?? []),
    },
    {
      type: 'week' as const,
      label: t('Weekly'),
      cards: byExpiry(resets.week ?? []),
    },
  ]

  // 折叠：卡一多，弹窗会被撑得老长（同「已绑账户」那套口径）。
  // 没手动点过时按张数决定：≤3 张展开、>3 张收起；收起时只留档头 + 最快到期时间。
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const isExpanded = (type: string, count: number) =>
    expanded[type] ?? count <= 3
  const toggle = (type: string, count: number) =>
    setExpanded((previous) => ({
      ...previous,
      [type]: !(previous[type] ?? count <= 3),
    }))

  return (
    <div className='flex flex-col gap-2'>
      <span className='text-muted-foreground text-xs font-medium'>
        {t('Reset cards')}
      </span>
      <div className='border-border/60 max-h-[46vh] overflow-y-auto rounded-lg border'>
        {groups.map((group) => {
          const open = isExpanded(group.type, group.cards.length)
          return (
            <div
              key={group.type}
              className='border-border/60 not-last:border-b flex flex-col'
            >
              <button
                type='button'
                onClick={() => toggle(group.type, group.cards.length)}
                aria-expanded={open}
                className='bg-muted/50 hover:bg-muted focus-visible:ring-ring/50 flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left focus-visible:ring-2 focus-visible:outline-hidden'
              >
                <ChevronRight
                  className={cn(
                    'text-muted-foreground size-3.5 shrink-0 transition-transform duration-150',
                    open && 'rotate-90'
                  )}
                />
                <span className='text-sm whitespace-nowrap'>{group.label}</span>
                <span
                  className={cn(
                    'font-mono text-sm tabular-nums',
                    group.cards.length > 0
                      ? 'text-foreground'
                      : 'text-muted-foreground/50'
                  )}
                >
                  ×{group.cards.length}
                </span>
                {!open && group.cards.length > 0 ? (
                  <span className='text-muted-foreground ml-auto truncate text-xs'>
                    {t('Expires')}{' '}
                    {formatResetsAt(group.cards[0].expires_at)}
                  </span>
                ) : null}
              </button>
              {open
                ? group.cards.map((card, index) => (
                    <div
                      key={card.id}
                      className='border-border/60 flex items-center gap-2 border-t px-3 py-1.5'
                    >
                      <span className='text-muted-foreground/70 w-3 shrink-0 font-mono text-xs tabular-nums'>
                        {index + 1}
                      </span>
                      <span className='text-muted-foreground truncate text-xs'>
                        {t('Expires')} {formatResetsAt(card.expires_at)}
                      </span>
                      {index === 0 ? (
                        <span className='bg-muted text-muted-foreground shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium'>
                          {t('Priority')}
                        </span>
                      ) : null}
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        className='ml-auto h-7 shrink-0 px-2.5 text-xs'
                        onClick={() => onUse({ type: group.type, card })}
                      >
                        {t('Use one')}
                      </Button>
                    </div>
                  ))
                : null}
            </div>
          )
        })}
      </div>
    </div>
  )
}

/**
 * 账户维度的编码套餐余量单元格。余量按账户查（多渠道共享同一账户只查一次、
 * 共享同一张卡）。
 *
 * 2026-09-11 起：账户开了监控（`coding_plan_provider`）就**进页面自动查询**并用进度条
 * 直显，不再需要点「查询」；统一由账户页工具栏的「自动刷新」开关控制轮询（默认 30s 一轮，
 * 与后端自动启停任务的 tick 对齐；关掉后只有手动刷新才更新）。只有当前页里开了监控的
 * 账户会发请求，量可控。
 */
export function CodingPlanQuotaCell({
  account,
  autoRefresh = true,
}: {
  account: Account
  autoRefresh?: boolean
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [detailsOpen, setDetailsOpen] = useState(false)
  const [pendingReset, setPendingReset] = useState<{
    type: 'five_hour' | 'week'
    card: AccountCodingPlanResetCard
  } | null>(null)
  const monitored = isCodingPlanMonitored(account.coding_plan_provider)

  const resetCardMutation = useMutation({
    mutationFn: (input: { type: 'five_hour' | 'week'; recordId: string }) =>
      resetAccountCodingPlanCard(account.id, input.type, input.recordId),
    onSuccess: () => {
      setPendingReset(null)
      toast.success(t('Reset card used'))
      void queryClient.invalidateQueries({
        queryKey: ['account-coding-plan-quota', account.id],
      })
    },
    onError: (error) => {
      toast.error(
        error instanceof Error ? error.message : t('Operation failed')
      )
    },
  })

  const pendingResetLabel =
    pendingReset?.type === 'week' ? t('Weekly') : t('5h')

  const { data, error, isError, isLoading, isFetching, refetch } = useQuery({
    queryKey: ['account-coding-plan-quota', account.id],
    queryFn: () => getAccountCodingPlanQuota(account.id),
    enabled: monitored,
    staleTime: QUOTA_REFRESH_MS,
    refetchInterval: autoRefresh && monitored ? QUOTA_REFRESH_MS : false,
    refetchOnWindowFocus: autoRefresh,
    retry: false,
  })

  if (!monitored) {
    return (
      <span className='text-muted-foreground text-xs'>
        {t('Not monitored')}
      </span>
    )
  }

  // 上游查询失败时后端仍回 200：success=false 与 HTTP 报错都算失败，原因挂 hover。
  const failed = isError || data?.success === false
  let failureReason = t('Query failed')
  if (isError) {
    failureReason = error instanceof Error ? error.message : t('Query failed')
  } else if (data?.error) {
    failureReason = data.error
  }

  const tiers = data?.tiers ?? []
  let body
  if (isLoading) {
    body = (
      <div className={TIER_GRID_CLASS}>
        <Skeleton className='h-1.5 w-full' />
        <Skeleton className='h-1.5 w-full' />
      </div>
    )
  } else if (failed) {
    body = (
      <span className='text-destructive text-xs' title={failureReason}>
        {t('Query failed')}
      </span>
    )
  } else if (tiers.length === 0) {
    body = (
      <span
        className='text-muted-foreground text-xs'
        title={t('No quota windows returned for this account.')}
      >
        —
      </span>
    )
  } else {
    body = (
      <div className={TIER_GRID_CLASS}>
        {tiers.map((tier) => (
          <QuotaTierRow
            key={tier.name}
            tier={tier}
            onOpen={() => setDetailsOpen(true)}
          />
        ))}
      </div>
    )
  }

  return (
    <div className='flex flex-col gap-1'>
      <div className='flex items-center gap-1'>
        <CodingPlanProviderLabel
          provider={account.coding_plan_provider}
          className='text-xs'
        />
        {data?.level ? (
          <span className='surface-tint-60 text-muted-foreground shrink-0 rounded px-1 py-0.5 text-[10px] font-medium'>
            {data.level}
          </span>
        ) : null}
        <TooltipProvider delay={100}>
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Query quota')}
                  onClick={() => void refetch()}
                />
              }
            >
              <RefreshCw
                className={cn('size-3.5', isFetching && 'animate-spin')}
              />
            </TooltipTrigger>
            <TooltipContent>{t('Query quota')}</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </div>
      {body}
      {!failed && data?.extra ? <ExtraCreditsLine extra={data.extra} /> : null}
      <Dialog
        open={detailsOpen}
        onOpenChange={setDetailsOpen}
        title={t('Coding plan quota')}
        description={[
          providerLabel(account.coding_plan_provider, t),
          data?.level,
        ]
          .filter(Boolean)
          .join(' ')}
        contentClassName='sm:max-w-md'
      >
        <div className='flex flex-col gap-5'>
          {tiers.map((tier) => (
            <QuotaTierDetail key={tier.name} tier={tier} />
          ))}
          {data?.extra ? <ExtraCreditsLine extra={data.extra} /> : null}
          {!failed && data?.resets ? (
            <ResetCardsSection
              resets={data.resets}
              onUse={(pending) => setPendingReset(pending)}
            />
          ) : null}
        </div>
      </Dialog>
      <Dialog
        open={pendingReset !== null}
        onOpenChange={(open) => {
          if (!open) setPendingReset(null)
        }}
        title={t('Use a reset card?')}
        description={
          pendingReset
            ? `${pendingResetLabel} · ${formatResetsAt(pendingReset.card.expires_at)}`
            : undefined
        }
        contentClassName='sm:max-w-sm'
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => setPendingReset(null)}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              variant='destructive'
              size='sm'
              disabled={resetCardMutation.isPending}
              onClick={() => {
                if (!pendingReset) return
                resetCardMutation.mutate({
                  type: pendingReset.type,
                  recordId: pendingReset.card.id,
                })
              }}
            >
              {t('Use one')}
            </Button>
          </>
        }
      >
        <p className='text-muted-foreground text-sm'>
          {t(
            'This restores the {{window}} quota to full. The card is spent for good.',
            { window: pendingResetLabel }
          )}
        </p>
      </Dialog>
    </div>
  )
}
