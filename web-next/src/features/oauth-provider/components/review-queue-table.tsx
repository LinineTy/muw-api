// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnFiltersState, PaginationState } from '@tanstack/react-table'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTablePage,
  DATA_TABLE_VIEW_MODES,
  useDataTable,
} from '@/components/data-table'
import { MultiSelect } from '@/components/multi-select'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useUserGroupOptions } from '@/features/model-groups/hooks/use-group-options'

import {
  deleteApplication,
  listApplicationsForReview,
  reviewApplication,
  updateApplicationStatus,
  type OAuthApplication,
} from '../api'
import {
  APPLICATION_STATUS_FILTER,
  APPLICATION_STATUS_LABELS,
  OAUTH_QUERY_KEY,
} from '../constants'
import { scopeTextList } from '../scopes'
import { useScopeCatalogLabels } from '../use-scope-labels'
import { useReviewQueueColumns } from './review-queue-columns'

export function ReviewQueueTable() {
  const { t } = useTranslation()
  const scopeLabels = useScopeCatalogLabels()
  const queryClient = useQueryClient()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 20,
  })
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([
    { id: 'status', value: ['pending'] },
  ])
  const [reviewTarget, setReviewTarget] = useState<{
    application: OAuthApplication
    action: 'approve' | 'reject'
  } | null>(null)
  const [disableTarget, setDisableTarget] = useState<OAuthApplication | null>(
    null
  )
  const [deleteTarget, setDeleteTarget] = useState<OAuthApplication | null>(
    null
  )
  const [note, setNote] = useState('')
  // 「允许的分组」：留空 = 不限制。审核时可改，不改就沿用申请人填的。
  const [allowedGroups, setAllowedGroups] = useState<string[]>([])
  // 分组候选 = 全站用户分组（与「分组定价」里的用户组同一份清单）。
  const { groups: groupOptions } = useUserGroupOptions()
  // 「允许下发分组」：默认开（库里的默认值也是开，升级不改变既有应用的行为）。
  const [groupClaimEnabled, setGroupClaimEnabled] = useState(true)

  const status =
    (
      columnFilters.find((filter) => filter.id === 'status')?.value as
        | string[]
        | undefined
    )?.[0] ?? ''

  const query = useQuery({
    queryKey: [
      ...OAUTH_QUERY_KEY,
      'review',
      status,
      pagination.pageIndex,
      pagination.pageSize,
    ],
    queryFn: () =>
      listApplicationsForReview({
        status,
        page: pagination.pageIndex + 1,
        pageSize: pagination.pageSize,
      }),
    placeholderData: (previous) => previous,
  })
  const items = query.data?.items ?? []

  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: OAUTH_QUERY_KEY })

  const reviewMutation = useMutation({
    mutationFn: (input: {
      application: OAuthApplication
      action: 'approve' | 'reject'
      note: string
      allowedGroups: string[]
      groupClaimEnabled: boolean
    }) =>
      reviewApplication(input.application.id, {
        action: input.action,
        scopes: input.application.scopes,
        redirect_uris: input.application.redirect_uris,
        allowed_groups: input.allowedGroups,
        group_claim_enabled: input.groupClaimEnabled,
        note: input.note,
      }),
    onSuccess: async (_data, input) => {
      toast.success(input.action === 'approve' ? t('Approved') : t('Rejected'))
      setReviewTarget(null)
      setNote('')
      await refresh()
    },
  })

  const statusMutation = useMutation({
    mutationFn: (application: OAuthApplication) =>
      updateApplicationStatus(application.id, 'disable'),
    onSuccess: async () => {
      toast.success(t('Disabled'))
      setDisableTarget(null)
      await refresh()
    },
  })

  const enableMutation = useMutation({
    mutationFn: (application: OAuthApplication) =>
      updateApplicationStatus(application.id, 'approve'),
    onSuccess: async () => {
      toast.success(t('Approved'))
      await refresh()
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (application: OAuthApplication) =>
      deleteApplication(application.id),
    onSuccess: async () => {
      toast.success(t('Deleted'))
      setDeleteTarget(null)
      await refresh()
    },
  })

  const busy =
    reviewMutation.isPending ||
    statusMutation.isPending ||
    enableMutation.isPending ||
    deleteMutation.isPending

  const columns = useReviewQueueColumns({
    busy,
    onApprove: (application) => {
      setNote('')
      setAllowedGroups(application.allowed_groups ?? [])
      setGroupClaimEnabled(application.group_claim_enabled ?? true)
      setReviewTarget({ application, action: 'approve' })
    },
    onReject: (application) => {
      setNote('')
      setReviewTarget({ application, action: 'reject' })
    },
    onToggleStatus: (application) => {
      if (application.status === 'approved') {
        setDisableTarget(application)
        return
      }
      enableMutation.mutate(application)
    },
    onDelete: setDeleteTarget,
  })

  const { table } = useDataTable({
    data: items,
    columns,
    columnFilters,
    onColumnFiltersChange: (updater) => {
      setColumnFilters(updater)
      setPagination((previous) => ({ ...previous, pageIndex: 0 }))
    },
    pagination,
    onPaginationChange: setPagination,
    manualFiltering: true,
    manualPagination: true,
    enableSorting: false,
    totalCount: query.data?.total ?? 0,
    ensurePageInRange: (pageCount) => {
      if (query.isSuccess && pagination.pageIndex >= Math.max(1, pageCount)) {
        setPagination((previous) => ({
          ...previous,
          pageIndex: Math.max(0, pageCount - 1),
        }))
      }
    },
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })

  const reviewApp = reviewTarget?.application

  return (
    <div className='flex h-full min-h-0 flex-col gap-3'>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={query.isLoading}
        isFetching={query.isFetching}
        emptyTitle={t('No applications')}
        emptyDescription={t(
          'Applications only work after approval. Callback addresses are matched exactly.'
        )}
        skeletonKeyPrefix='oauth-review-skeleton'
        enableCardView
        // 审核是逐列扫的工作列表，默认表格视图（同订单中心的管理列表）。
        defaultViewMode={DATA_TABLE_VIEW_MODES.TABLE}
        viewModeStorageKey='oauth-review:view-mode'
        toolbarProps={{
          // 审核接口没有关键字搜索，这里只留状态筛选，避免放一个不生效的搜索框。
          customSearch: null,
          filters: [
            {
              columnId: 'status',
              title: t('Status'),
              options: APPLICATION_STATUS_FILTER.map((value) => ({
                value,
                label: t(APPLICATION_STATUS_LABELS[value]),
              })),
              singleSelect: true,
            },
          ],
        }}
        className='min-h-0 flex-1'
      />

      <ConfirmDialog
        open={reviewTarget !== null}
        onOpenChange={(open) => {
          if (!open) setReviewTarget(null)
        }}
        title={
          reviewTarget?.action === 'approve'
            ? t('Approve as applied')
            : t('Reject')
        }
        desc={t(
          'Applications only work after approval. Callback addresses are matched exactly.'
        )}
        confirmText={
          reviewTarget?.action === 'approve'
            ? t('Approve as applied')
            : t('Reject')
        }
        isLoading={reviewMutation.isPending}
        handleConfirm={() => {
          if (reviewTarget) {
            reviewMutation.mutate({
              ...reviewTarget,
              note,
              allowedGroups,
              groupClaimEnabled,
            })
          }
        }}
      >
        {reviewApp ? (
          <div className='flex flex-col gap-2 text-sm'>
            <span className='flex flex-wrap gap-x-2'>
              <span className='text-muted-foreground'>{t('Requested by')}</span>
              <span>{reviewApp.owner_username || '-'}</span>
            </span>
            <span className='flex flex-wrap gap-x-2'>
              <span className='text-muted-foreground'>
                {t('Requested scopes')}
              </span>
              <span>
                {scopeTextList(reviewApp.scopes, t, scopeLabels).join(' · ')}
              </span>
            </span>
            {reviewTarget?.action === 'approve' ? (
              <>
                <div className='flex flex-col gap-1.5'>
                  <Label htmlFor='oauth-review-groups'>
                    {t('Allowed groups')}
                  </Label>
                  <MultiSelect
                    id='oauth-review-groups'
                    options={groupOptions.map((group) => ({
                      label: group,
                      value: group,
                    }))}
                    selected={allowedGroups}
                    onChange={setAllowedGroups}
                    placeholder={t('Leave empty to allow every group')}
                    allowCreate
                  />
                  <span className='text-muted-foreground text-xs'>
                    {t(
                      'Users outside these groups cannot sign in with this application.'
                    )}
                  </span>
                </div>
                <div className='flex items-start justify-between gap-3'>
                  <div className='flex flex-col gap-1'>
                    <Label htmlFor='oauth-review-group-claim'>
                      {t('Send the group claim')}
                    </Label>
                    <span className='text-muted-foreground text-xs'>
                      {t(
                        'When off, this application never receives the user\u2019s group, even if it requested the group scope.'
                      )}
                    </span>
                  </div>
                  <Switch
                    id='oauth-review-group-claim'
                    checked={groupClaimEnabled}
                    onCheckedChange={setGroupClaimEnabled}
                  />
                </div>
              </>
            ) : null}
            <span className='flex flex-col gap-1'>
              <span className='text-muted-foreground'>
                {t('Redirect URIs')}
              </span>
              {reviewApp.redirect_uris.map((uri) => (
                <span key={uri} className='font-mono text-xs'>
                  {uri}
                </span>
              ))}
            </span>
            {reviewApp.apply_reason ? (
              <span className='flex flex-wrap gap-x-2'>
                <span className='text-muted-foreground'>
                  {t('Reason for the request')}
                </span>
                <span>{reviewApp.apply_reason}</span>
              </span>
            ) : null}
            <div className='flex flex-col gap-1.5'>
              <Label htmlFor='oauth-review-note'>{t('Review note')}</Label>
              <Textarea
                id='oauth-review-note'
                rows={2}
                value={note}
                onChange={(event) => setNote(event.target.value)}
              />
            </div>
          </div>
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog
        open={disableTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDisableTarget(null)
        }}
        title={t('Disable')}
        desc={t(
          'Are you sure you want to disable application "{{name}}"? Users can no longer sign in with it.',
          { name: disableTarget?.name ?? '' }
        )}
        destructive
        isLoading={statusMutation.isPending}
        handleConfirm={() => {
          if (disableTarget) statusMutation.mutate(disableTarget)
        }}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title={t('Delete')}
        desc={t(
          'Are you sure you want to delete application "{{name}}"? This action cannot be undone.',
          { name: deleteTarget?.name ?? '' }
        )}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget)
        }}
      />
    </div>
  )
}
