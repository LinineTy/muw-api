// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, Check, Loader2, RefreshCw, ShieldAlert, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatTimestampToDate } from '@/lib/format'

import { getProbeFlags, getProbeGuardStats, updateProbeFlag } from './api'
import type { CadenceEvidence, ProbeFlag } from './types'

/** 测活检测：命中列表 + 复核。
 *
 *  两条判据共用一个队列：prompt_scan（同一话术跨多模型）/ cadence（长时间机器节律）。
 *  默认只打标，处置（停用）由人在这里点 —— 不做自动封禁。 */
export function ProbeGuard() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState('tagged')
  const [pendingDisable, setPendingDisable] = useState<ProbeFlag | null>(null)

  const statusOptions = [
    { value: 'tagged', label: t('Tagged') },
    { value: 'confirmed', label: t('Confirmed') },
    { value: 'dismissed', label: t('Dismissed') },
    { value: 'all', label: t('All') },
  ]

  const listQuery = useQuery({
    queryKey: ['probe-guard', 'flags', status],
    queryFn: () =>
      getProbeFlags({
        status: status === 'all' ? undefined : status,
        page: 1,
        page_size: 100,
      }),
  })
  const statsQuery = useQuery({
    queryKey: ['probe-guard', 'stats'],
    queryFn: getProbeGuardStats,
  })

  const reviewMutation = useMutation({
    mutationFn: (vars: { id: number; status: string; action?: string }) =>
      updateProbeFlag(vars.id, vars),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      setPendingDisable(null)
      void queryClient.invalidateQueries({ queryKey: ['probe-guard'] })
    },
    onError: () => toast.error(t('Request failed')),
  })

  const flags = listQuery.data?.data?.items ?? []
  const counts = statsQuery.data?.data?.status ?? {}

  const renderKind = (flag: ProbeFlag) =>
    flag.kind === 'cadence' ? (
      <Badge variant='secondary'>{t('Cadence')}</Badge>
    ) : (
      <Badge variant='outline'>{t('Prompt scan')}</Badge>
    )

  const renderEvidence = (flag: ProbeFlag) => {
    if (flag.kind !== 'cadence') {
      return <span className='text-muted-foreground'>-</span>
    }
    let ev: CadenceEvidence | null = null
    try {
      ev = flag.evidence ? (JSON.parse(flag.evidence) as CadenceEvidence) : null
    } catch {
      ev = null
    }
    if (!ev) {
      return <span className='text-muted-foreground'>-</span>
    }
    return t(
      '{{hours}} h · {{requests}} requests · {{prompts}} distinct prompts · {{percent}}% non-stream',
      {
        hours: ((ev.span_minutes ?? 0) / 60).toFixed(1),
        requests: ev.requests ?? 0,
        prompts: ev.distinct_prompts ?? 0,
        percent: ev.non_stream_percent ?? 0,
      }
    )
  }

  const renderStatus = (flag: ProbeFlag) => {
    if (flag.status === 'confirmed') {
      return <Badge variant='secondary'>{t('Confirmed')}</Badge>
    }
    if (flag.status === 'dismissed') {
      return <Badge variant='outline'>{t('Dismissed')}</Badge>
    }
    return <Badge>{t('Tagged')}</Badge>
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <ShieldAlert className='size-4' aria-hidden='true' />
          <span className='truncate'>{t('Probe Guard')}</span>
          <Badge variant='outline' className='shrink-0'>
            Root
          </Badge>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Select
          items={statusOptions}
          value={status}
          onValueChange={(value) => setStatus(String(value))}
        >
          <SelectTrigger className='h-9'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {statusOptions.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  <span className='whitespace-nowrap'>{option.label}</span>
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        <TooltipProvider delay={100}>
          <Tooltip>
            <TooltipTrigger
              render={
                <Button
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Refresh')}
                  onClick={() => {
                    void listQuery.refetch()
                    void statsQuery.refetch()
                  }}
                >
                  <RefreshCw
                    className={
                      listQuery.isFetching ? 'size-4 animate-spin' : 'size-4'
                    }
                  />
                </Button>
              }
            />
            <TooltipContent>{t('Refresh')}</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mb-3 flex flex-wrap items-center gap-2'>
          <span className='text-muted-foreground text-sm'>
            {t('Probe Guard hits')}
          </span>
          <Badge>
            {t('Tagged')} · {counts.tagged ?? 0}
          </Badge>
          <Badge variant='secondary'>
            {t('Confirmed')} · {counts.confirmed ?? 0}
          </Badge>
          <Badge variant='outline'>
            {t('Dismissed')} · {counts.dismissed ?? 0}
          </Badge>
        </div>

        {listQuery.isPending ? (
          <div className='flex items-center justify-center py-12'>
            <Loader2 className='text-muted-foreground size-5 animate-spin' />
          </div>
        ) : (
          <StaticDataTable
            className='rounded-md border'
            tableClassName='min-w-[980px]'
            data={flags}
            getRowKey={(flag) => flag.id}
            empty={flags.length === 0}
            emptyContent={t('No probe hits yet')}
            columns={[
              {
                id: 'time',
                header: t('Time'),
                className: 'w-44',
                cellClassName: 'text-xs whitespace-nowrap',
                cell: (flag) => formatTimestampToDate(flag.window_end),
              },
              {
                id: 'kind',
                header: t('Type'),
                className: 'w-28',
                cell: (flag) => renderKind(flag),
              },
              {
                id: 'user',
                header: t('User'),
                className: 'w-40',
                cellClassName: 'text-xs',
                cell: (flag) =>
                  flag.username
                    ? `#${flag.user_id} ${flag.username}`
                    : `#${flag.user_id}`,
              },
              {
                id: 'sample',
                header: t('Sample prompt'),
                cellClassName: 'max-w-[260px] text-xs',
                // 节律类：第一行放证据摘要（连续多久/多少请求/几条话术），第二行放样本话术。
                cell: (flag) =>
                  flag.kind === 'cadence' ? (
                    <div className='space-y-0.5'>
                      <div className='truncate'>{renderEvidence(flag)}</div>
                      <div className='text-muted-foreground truncate font-mono text-[11px]'>
                        {flag.prompt_sample}
                      </div>
                    </div>
                  ) : (
                    <span className='block truncate font-mono'>
                      {flag.prompt_sample}
                    </span>
                  ),
              },
              {
                id: 'models',
                header: t('Distinct models'),
                className: 'w-32',
                cellClassName: 'text-xs',
                cell: (flag) => (
                  <TooltipProvider delay={100}>
                    <Tooltip>
                      <TooltipTrigger
                        render={<span>{flag.distinct_models}</span>}
                      />
                      <TooltipContent>
                        <span className='max-w-[320px] whitespace-normal'>
                          {flag.models}
                        </span>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                ),
              },
              {
                id: 'requests',
                header: t('Requests'),
                className: 'w-24',
                cellClassName: 'text-xs',
                cell: (flag) => flag.request_count,
              },
              {
                id: 'score',
                header: t('Score'),
                className: 'w-20',
                cellClassName: 'text-xs',
                cell: (flag) => flag.score,
              },
              {
                id: 'status',
                header: t('Status'),
                className: 'w-28',
                cell: (flag) => renderStatus(flag),
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'w-28 text-right',
                cell: (flag) =>
                  flag.status === 'tagged' ? (
                    <div className='flex justify-end gap-1'>
                      <TooltipProvider delay={100}>
                        <Tooltip>
                          <TooltipTrigger
                            render={
                              <Button
                                variant='ghost'
                                size='icon-sm'
                                aria-label={t('Approve')}
                                disabled={reviewMutation.isPending}
                                onClick={() =>
                                  reviewMutation.mutate({
                                    id: flag.id,
                                    status: 'confirmed',
                                  })
                                }
                              >
                                <Check className='size-4' />
                              </Button>
                            }
                          />
                          <TooltipContent>{t('Approve')}</TooltipContent>
                        </Tooltip>
                        <Tooltip>
                          <TooltipTrigger
                            render={
                              <Button
                                variant='ghost'
                                size='icon-sm'
                                aria-label={t('Disable user')}
                                disabled={reviewMutation.isPending}
                                onClick={() => setPendingDisable(flag)}
                              >
                                <Ban className='size-4' />
                              </Button>
                            }
                          />
                          <TooltipContent>{t('Disable user')}</TooltipContent>
                        </Tooltip>
                        <Tooltip>
                          <TooltipTrigger
                            render={
                              <Button
                                variant='ghost'
                                size='icon-sm'
                                aria-label={t('Dismiss')}
                                disabled={reviewMutation.isPending}
                                onClick={() =>
                                  reviewMutation.mutate({
                                    id: flag.id,
                                    status: 'dismissed',
                                  })
                                }
                              >
                                <X className='size-4' />
                              </Button>
                            }
                          />
                          <TooltipContent>{t('Dismiss')}</TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                    </div>
                  ) : (
                    <span className='text-muted-foreground text-xs'>
                      {flag.remark || '-'}
                    </span>
                  ),
              },
            ]}
          />
        )}

        <ConfirmDialog
          open={pendingDisable !== null}
          onOpenChange={(open) => {
            if (!open) setPendingDisable(null)
          }}
          title={t('Disable user')}
          desc={
            pendingDisable
              ? `#${pendingDisable.user_id} ${pendingDisable.username} · ${
                  pendingDisable.kind === 'cadence'
                    ? t('Cadence')
                    : pendingDisable.prompt_sample
                }`
              : ''
          }
          confirmText={t('Disable user')}
          destructive
          isLoading={reviewMutation.isPending}
          handleConfirm={() => {
            if (pendingDisable) {
              reviewMutation.mutate({
                id: pendingDisable.id,
                status: 'confirmed',
                action: 'disable',
              })
            }
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
