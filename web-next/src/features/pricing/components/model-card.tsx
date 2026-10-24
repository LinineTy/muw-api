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
import { Check, Copy } from 'lucide-react'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { successRateVariant } from '@/features/model-health/lib/success-rate-tier'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { ModelHealthPoint } from '../hooks/use-model-health-status'
import {
  getDynamicDisplayGroupRatio,
  getDynamicPricingSummary,
} from '../lib/dynamic-price'
import { parseTags } from '../lib/filters'
import { isTokenBasedModel } from '../lib/model-helpers'
import { formatFixedPrice, formatGroupPrice } from '../lib/price'
import { taskPriceLabel } from '../lib/task-price-display'
import type { PricingModel, TokenUnit } from '../types'
import { EndpointIcon } from './endpoint-icon'
import { ModelCardSparkline } from './model-card-sparkline'

export interface ModelCardProps {
  model: PricingModel
  /** Group this card is rendered under — prices reflect this group's ratio. */
  group?: string
  /** Active group filter — falls back to the model's best group price. */
  selectedGroup?: string
  /** 24h 健康度（成功率 + 24 桶折线）。undefined = 该模型无数据。 */
  health?: ModelHealthPoint
  /** 是否渲染健康度一行（未登录 / 整站没有健康数据时为 false，不占高度） */
  showHealth?: boolean
  onClick: () => void
  tokenUnit?: TokenUnit
  showRechargePrice?: boolean
  priceRate?: number
  usdExchangeRate?: number
}

/** 分档色与模型健康页 textColorMap 同源：success/info/warning/destructive。 */
const tierTextClass = {
  success: 'text-success',
  info: 'text-info',
  warning: 'text-warning',
  danger: 'text-destructive',
} as const

/**
 * 模型卡（与设计稿 card-lab 定稿一致）：
 * 1. 32px 档片 + 模型名（超长截断，给右上复制按钮留位）+ 厂商名
 * 2. 大字价格（输出/固定价）+ 副行（输入 / 缓存读）
 * 3. 24h 健康度折线 + 百分比（四档语义色）
 * 4. 端点图标 + 能力标签
 */
export const ModelCard = memo(function ModelCard(props: ModelCardProps) {
  const { t, i18n } = useTranslation()
  const { copyToClipboard, copiedText } = useCopyToClipboard({ notify: false })
  const tokenUnit = props.tokenUnit ?? ('M' as TokenUnit)
  const priceRate = props.priceRate ?? 1
  const usdExchangeRate = props.usdExchangeRate ?? 1
  const showRechargePrice = props.showRechargePrice ?? false
  const model = props.model
  const group = props.group
  const selectedGroup = props.selectedGroup
  // Flat grid mode: explicit group > active group filter > the model's best (lowest-ratio) group.
  const groupRatio = model.group_ratio || {}
  const effectiveGroup =
    group ??
    (selectedGroup && (model.enable_groups || []).includes(selectedGroup)
      ? selectedGroup
      : (model.enable_groups || [])
          .filter((g) => typeof groupRatio[g] === 'number')
          .sort((a, b) => groupRatio[a] - groupRatio[b])[0]) ??
    ''
  const isTokenBased = isTokenBasedModel(model)
  const isDynamicPricing =
    model.billing_mode === 'tiered_expr' && Boolean(model.billing_expr)
  const hasCachedPrice = isTokenBased && model.cache_ratio != null

  const modelIconKey = model.icon || model.vendor_icon
  const modelIcon = modelIconKey ? getLobeIcon(modelIconKey, 19) : null
  const initial = model.model_name?.charAt(0).toUpperCase() || '?'

  const tags = parseTags(model.tags)
  const endpoints = (model.supported_endpoint_types || []).filter(
    (e) => e !== 'openai'
  )
  const visibleTags = tags.slice(0, 3)
  const visibleEndpoints = endpoints.slice(0, 2)
  const hiddenCount =
    tags.length -
    visibleTags.length +
    (endpoints.length - visibleEndpoints.length)

  const health = props.health
  const healthTier = health ? successRateVariant(health.rate) : null
  const healthClass = healthTier
    ? tierTextClass[healthTier]
    : 'text-muted-foreground/70'

  const priceOptions = {
    tokenUnit,
    showRechargePrice,
    priceRate,
    usdExchangeRate,
  } as const

  // 大字价格 + 副行（副行只放输入/缓存读；缺字段直接不出现，不写占位符）
  let bigPrice: string | null = null
  let bigPriceUnit: string | null = null
  let subPrices: { label: string; value: string }[] = []
  // 动态计费里带区间/任务用量/超多条的，保留原来的多条目写法，避免丢信息
  let complexPrice: ReactNode = null

  const dynamicSummary = isDynamicPricing
    ? getDynamicPricingSummary(model, {
        ...priceOptions,
        groupRatioMultiplier: getDynamicDisplayGroupRatio(
          model,
          effectiveGroup
        ),
      })
    : null

  if (dynamicSummary?.isSpecialExpression) {
    complexPrice = (
      <span className='text-amber-700 dark:text-amber-300'>
        {t('Special billing expression')}
      </span>
    )
  } else if (
    dynamicSummary &&
    (dynamicSummary.isTaskUsage ||
      dynamicSummary.entries.length > 4 ||
      dynamicSummary.entries.some(
        (entry) => Boolean(entry.formattedRange) || entry.labelKind === 'schema'
      ))
  ) {
    complexPrice = (
      <>
        {dynamicSummary.entries.map((entry, index) => (
          <span
            key={entry.key}
            className='flex items-baseline gap-1.5 whitespace-nowrap'
          >
            {index > 0 && (
              <span className='text-muted-foreground/40 -mx-1'>·</span>
            )}
            <span className='text-muted-foreground'>
              {entry.labelKind === 'schema'
                ? taskPriceLabel(entry.description, entry.field, i18n.language)
                : t(entry.shortLabel)}{' '}
              <span className='text-foreground font-mono font-semibold'>
                {entry.formatted}
              </span>
            </span>
          </span>
        ))}
      </>
    )
  } else if (dynamicSummary && dynamicSummary.entries.length > 0) {
    const primary =
      dynamicSummary.primaryEntries.find(
        (entry) => entry.shortLabel === 'Output'
      ) ?? dynamicSummary.primaryEntries[0]
    const rest = [
      ...dynamicSummary.primaryEntries.filter((entry) => entry !== primary),
      ...dynamicSummary.secondaryEntries.filter(
        (entry) => entry.variable?.group === 'cache'
      ),
    ]
    bigPrice = primary?.formatted ?? null
    if (primary?.unit === 'token') {
      bigPriceUnit = `${t(primary.shortLabel)} / ${tokenUnit === 'K' ? '1K' : '1M'}`
    }
    subPrices = rest.map((entry) => ({
      label: t(entry.shortLabel),
      value: entry.formatted,
    }))
  } else if (dynamicSummary) {
    complexPrice = (
      <span className='text-muted-foreground'>{t('Dynamic Pricing')}</span>
    )
  } else if (isTokenBased) {
    const unit = `${t('Output')} / ${tokenUnit === 'K' ? '1K' : '1M'}`
    const output = formatGroupPrice(
      model,
      effectiveGroup,
      'output',
      tokenUnit,
      showRechargePrice,
      priceRate,
      usdExchangeRate,
      model.group_ratio || {}
    )
    bigPrice = output
    bigPriceUnit = unit
    subPrices = [
      {
        label: t('Input'),
        value: formatGroupPrice(
          model,
          effectiveGroup,
          'input',
          tokenUnit,
          showRechargePrice,
          priceRate,
          usdExchangeRate,
          model.group_ratio || {}
        ),
      },
      ...(hasCachedPrice
        ? [
            {
              label: t('Cached'),
              value: formatGroupPrice(
                model,
                effectiveGroup,
                'cache',
                tokenUnit,
                showRechargePrice,
                priceRate,
                usdExchangeRate,
                model.group_ratio || {}
              ),
            },
          ]
        : []),
    ]
  } else {
    bigPrice = formatFixedPrice(
      model,
      effectiveGroup,
      showRechargePrice,
      priceRate,
      usdExchangeRate,
      model.group_ratio || {}
    )
    bigPriceUnit = `/ ${t('request')}`
  }

  const copied = copiedText === model.model_name

  return (
    <div
      role='button'
      tabIndex={0}
      onClick={props.onClick}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          props.onClick()
        }
      }}
      className={cn(
        'group/card bg-card relative flex min-h-[214px] cursor-pointer flex-col justify-between gap-2 rounded-xl border p-4 transition-colors',
        'hover:border-primary/40 hover:shadow-md focus-visible:ring-ring/40 focus-visible:ring-2 focus-visible:outline-none'
      )}
    >
      {/* 1. 档片 + 名称 + 厂商；名称截断并给右上复制按钮留 32px */}
      <div className='flex min-w-0 items-start gap-2.5'>
        <div
          data-shell-surface='tile'
          className='border-border/40 flex size-8 shrink-0 items-center justify-center rounded-[10px] border bg-[var(--surface-panel)]'
        >
          {modelIcon || (
            <span className='text-muted-foreground text-xs font-bold'>
              {initial}
            </span>
          )}
        </div>
        <div className='min-w-0 flex-1 pr-8'>
          <h3
            title={model.model_name}
            className='text-foreground truncate font-mono text-[13.5px] leading-tight font-semibold'
          >
            {model.model_name}
          </h3>
          {model.vendor_name ? (
            <div className='text-muted-foreground mt-0.5 truncate text-[9.5px] leading-tight'>
              {model.vendor_name}
            </div>
          ) : null}
        </div>
      </div>

      <button
        type='button'
        title={t('Copy model name')}
        aria-label={t('Copy model name')}
        onClick={(e) => {
          e.stopPropagation()
          void copyToClipboard(model.model_name)
        }}
        className={cn(
          'text-muted-foreground hover:text-foreground absolute top-4 right-4 flex size-6 items-center justify-center rounded-[7px] border transition-colors',
          copied && 'text-success border-success/45'
        )}
      >
        {copied ? (
          <Check className='size-3' aria-hidden='true' />
        ) : (
          <Copy className='size-3' aria-hidden='true' />
        )}
      </button>

      {/* 2. 价格：大字 + 单位，副行只放输入/缓存读 */}
      <div className='flex min-w-0 flex-col gap-1'>
        {complexPrice ? (
          <div className='text-[13px] leading-tight'>
            <div className='flex flex-wrap items-baseline gap-x-2 gap-y-0.5'>
              {complexPrice}
            </div>
          </div>
        ) : (
          <>
            <div className='flex min-w-0 items-baseline gap-1'>
              <span className='text-foreground truncate font-mono text-[24px] leading-none font-semibold tracking-tight'>
                {bigPrice ?? '-'}
              </span>
              {bigPriceUnit ? (
                <span className='text-muted-foreground shrink-0 text-[10px]'>
                  {bigPriceUnit}
                </span>
              ) : null}
            </div>
            <div className='text-muted-foreground min-h-[14px] truncate font-mono text-[10.5px] leading-[14px]'>
              {subPrices.map((item, index) => (
                <span key={item.label}>
                  {index > 0 ? <span className='px-1'>·</span> : null}
                  {item.label}{' '}
                  <span className='text-foreground text-[11.5px] font-semibold'>
                    {item.value}
                  </span>
                </span>
              ))}
            </div>
          </>
        )}
      </div>

      {/* 3. 健康度：24h 折线 + 百分比（无数据 = 虚线 + —） */}
      {props.showHealth ? (
        <div className='flex min-w-0 items-end gap-2'>
          <div className={cn('h-[30px] min-w-0 flex-1', healthClass)}>
            <ModelCardSparkline series={health?.series} />
          </div>
          <span
            className={cn(
              'shrink-0 font-mono text-[12.5px] leading-none font-semibold tabular-nums',
              healthClass
            )}
            title={
              health
                ? `${t('24h success rate')}: ${health.rate.toFixed(1)}%`
                : undefined
            }
          >
            {health ? `${health.rate.toFixed(1)}%` : '—'}
          </span>
        </div>
      ) : null}

      {/* 4. 端点（左）+ 标签（右） */}
      <div className='flex min-w-0 items-center justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-1'>
          {visibleEndpoints.map((endpoint) => (
            <span
              key={endpoint}
              title={endpoint}
              className='text-muted-foreground flex size-[18px] shrink-0 items-center justify-center'
            >
              <EndpointIcon endpoint={endpoint} />
            </span>
          ))}
        </div>
        <div className='flex min-w-0 items-center justify-end gap-1 overflow-hidden'>
          {visibleTags.map((tag) => (
            <span
              key={tag}
              className='bg-muted border-border text-muted-foreground shrink-0 rounded-full border px-1.5 py-px text-[10px] leading-[14px] whitespace-nowrap'
            >
              {tag}
            </span>
          ))}
          {hiddenCount > 0 ? (
            <span className='text-muted-foreground/60 shrink-0 text-[10px]'>
              +{hiddenCount}
            </span>
          ) : null}
        </div>
      </div>
    </div>
  )
})
