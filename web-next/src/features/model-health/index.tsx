// @muw-owned
import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, EyeOff, RefreshCw, Search, X } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { PageTransition } from '@/components/page-transition'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { MobileToggleMenu, ToggleMenuItem, TogglePill } from '@/components/ui/responsive-toggle'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'

import { getModelHealth } from './api'
import { HealthLegend } from './components/health-legend'
import { ModelHealthCard } from './components/model-health-card'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import { ModelHealthSummary } from './components/model-health-summary'
import { summarizeModelHealth } from './lib/summary'
import type { ModelHealthRow } from './types'

export function ModelHealth() {
  const { t } = useTranslation()
  // 天数选项走 i18n("24 Hours"/"7 Days"/"30 Days"),跟随用户语言显示。
  const DAY_OPTIONS = [
    { value: 1, label: t('24 Hours') },
    { value: 7, label: t('7 Days') },
    { value: 30, label: t('30 Days') },
  ]
  const [days, setDays] = useState(1)
  const [unhealthyOnly, setUnhealthyOnly] = useState(false)
  // 隐藏渠道瓷砖那一行（含翻页器），只留模型卡头部；不持久化，每次进来默认显示
  const [hideChannels, setHideChannels] = useState(false)
  const [search, setSearch] = useState('')
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = Boolean(userRole && userRole >= ROLE.ADMIN)

  const healthQuery = useQuery({
    queryKey: ['model-health', days, unhealthyOnly],
    queryFn: () =>
      getModelHealth({
        days,
        unhealthy: unhealthyOnly || undefined,
      }),
    retry: false,
  })

  const rows = healthQuery.data?.data ?? []

  // Group rows by model, preserving first-seen order, then sort by name.
  const groups = new Map<string, ModelHealthRow[]>()
  for (const row of rows) {
    const list = groups.get(row.model_name)
    if (list) list.push(row)
    else groups.set(row.model_name, [row])
  }
  const allModelNames = [...groups.keys()].sort((a, b) => a.localeCompare(b))
  const keyword = search.trim().toLowerCase()
  const modelNames = keyword
    ? allModelNames.filter(
        (name) =>
          name.toLowerCase().includes(keyword) ||
          (groups.get(name) ?? []).some((row) =>
            (row.channel_name ?? "").toLowerCase().includes(keyword)
          )
      )
    : allModelNames

  let content: ReactNode
  if (healthQuery.isLoading) {
    content = (
      <div className='bg-card space-y-3 rounded-lg border p-3 sm:p-4'>
        <Skeleton className='h-20 w-full' />
        <Skeleton className='h-20 w-full' />
        <Skeleton className='h-20 w-full' />
      </div>
    )
  } else if (modelNames.length === 0) {
    content = (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>{t('No health data yet')}</EmptyTitle>
          <EmptyDescription>
            {t(
              'Enable scheduled channel tests or run a manual test to start collecting health data.'
            )}
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  } else {
    // 汇总统计跟随当前查询范围(天数/仅不健康)：口径抽到 lib/summary.ts（唯一来源），
    // 桌面"健康度"小组件复用同一份，避免两处口径漂移。
    const stats = summarizeModelHealth(rows)
    const {
      channelCount,
      totalTests,
      successRate,
      avgResponseTime,
      unhealthyModelCount,
      trafficModelCount,
    } = stats

    content = (
      <div className='space-y-3'>
        <ModelHealthSummary
          modelCount={modelNames.length}
          channelCount={channelCount}
          totalTests={totalTests}
          successRate={successRate}
          avgResponseTime={avgResponseTime}
          unhealthyModelCount={unhealthyModelCount}
          trafficModelCount={trafficModelCount}
          hideLatency={!isAdmin}
        />
        <HealthLegend />
        {/* 模型卡两列（≥1120px）：渠道少的模型不再右边空一大片，一行能看两个模型 */}
        <div className='grid grid-cols-1 gap-3 sm:gap-4 md:grid-cols-2 xl:grid-cols-3'>
          {modelNames.map((name) => (
            <ModelHealthCard
              key={name}
              modelName={name}
              rows={groups.get(name) ?? []}
              hideChannels={hideChannels}
            />
          ))}
        </div>
      </div>
    )
  }

  return (
    <PageTransition className='space-y-6'>
      {/* 标题区对齐公开页（排行榜 / 模型广场同一套字号与说明） */}
      <section className='space-y-2'>
        <div className='flex items-center gap-2'>
          <h1 className='text-[clamp(1.75rem,4vw,2.5rem)] leading-[1.15] font-bold tracking-tight'>
            {t('Model Health')}
          </h1>
          <button
            type='button'
            onClick={() => healthQuery.refetch()}
            className='text-muted-foreground hover:text-foreground p-1'
            title={t('Refresh')}
            aria-label={t('Refresh')}
          >
            <RefreshCw
              className={cn('size-4', healthQuery.isFetching && 'animate-spin')}
            />
          </button>
        </div>
        <p className='text-muted-foreground/80 max-w-2xl text-sm'>
          {t(
            'Success rate and latency per model and channel, from recent liveness checks'
          )}
        </p>
      </section>
      <div className='flex flex-wrap items-center gap-2'>
        <div className='relative w-full sm:w-[280px]'>
          <Search className='text-muted-foreground/60 pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2' />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('Search models')}
            aria-label={t('Search models')}
            className='h-9 pl-10'
          />
          {search ? (
            <button
              type='button'
              onClick={() => setSearch('')}
              aria-label={t('Clear')}
              className='text-muted-foreground hover:text-foreground absolute top-1/2 right-2.5 -translate-y-1/2'
            >
              <X className='size-3.5' />
            </button>
          ) : null}
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Select
            value={days}
            onValueChange={(value) => setDays(Number(value))}
            items={DAY_OPTIONS}
          >
            <SelectTrigger className='h-9'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {DAY_OPTIONS.map((option) => (
                  <SelectItem key={option.value} value={option.value}>
                    <span className='whitespace-nowrap'>{option.label}</span>
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <TogglePill
            id='model-health-unhealthy-only'
            label={t('Only unhealthy')}
            icon={<AlertTriangle className='text-muted-foreground size-4' />}
            checked={unhealthyOnly}
            onCheckedChange={setUnhealthyOnly}
          />
          <TogglePill
            id='model-health-hide-channels'
            label={t('Hide channels')}
            icon={<EyeOff className='text-muted-foreground size-4' />}
            checked={hideChannels}
            onCheckedChange={setHideChannels}
          />
          <MobileToggleMenu>
            <ToggleMenuItem
              label={t('Only unhealthy')}
              icon={<AlertTriangle className='size-4' />}
              checked={unhealthyOnly}
              onCheckedChange={setUnhealthyOnly}
            />
            <ToggleMenuItem
              label={t('Hide channels')}
              icon={<EyeOff className='size-4' />}
              checked={hideChannels}
              onCheckedChange={setHideChannels}
            />
          </MobileToggleMenu>
        </div>
      </div>
      {content}
    </PageTransition>
  )
}
