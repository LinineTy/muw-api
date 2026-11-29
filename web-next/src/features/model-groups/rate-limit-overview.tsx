// @muw-owned
import { useQuery } from '@tanstack/react-query'
import {
  flexRender,
  getCoreRowModel,
  getFacetedRowModel,
  getFacetedUniqueValues,
  getFilteredRowModel,
  useReactTable,
  type ColumnDef,
  type ColumnFiltersState,
} from '@tanstack/react-table'
import { ChevronRight, Pencil, Plus, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTableToolbar, MobileCardList } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useMediaQuery } from '@/hooks'

import * as api from './api'
import type { ChannelOption } from './api'
import {
  GROUPS,
  SCOPES,
  conditionOf,
  groupMeta,
  groupOf,
  isBlankLimit,
  limitText,
  liveLimits,
  modelOptionsForChannel,
  rangeText,
  scopeShort,
  stateLabelKey,
  stateOf,
  targetOf,
  type LimitGroup,
  type LimitState,
  type Translate,
} from './rate-limit-meta'
import type { ModelGroup } from './types'

type ObjectType = 'user_group' | 'user' | 'channel' | 'model'

const OBJECT_TYPE_LABEL: Record<ObjectType, string> = {
  user_group: 'User group',
  user: 'User',
  channel: 'Channel',
  model: 'Model',
}

type Props = {
  limits: api.RateLimit[]
  groups: ModelGroup[]
  userGroups: string[]
  models: string[]
  channels: ChannelOption[]
  onNew: (scope?: string) => void
  onEdit: (row: api.RateLimit) => void
  onDelete: (id: number) => void
  deleting?: boolean
}

/** 限制概览：外层三张分组卡，明细进分组弹窗（组内按"限制类型"切）。 */
export function RateLimitOverview({
  limits,
  groups,
  userGroups,
  models,
  channels,
  onNew,
  onEdit,
  onDelete,
  deleting,
}: Props) {
  const { t } = useTranslation()
  const [openGroup, setOpenGroup] = useState<LimitGroup | null>(null)
  const [groupFilter, setGroupFilter] = useState<LimitState | 'all'>('all')
  const [queryOpen, setQueryOpen] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<api.RateLimit | null>(null)

  const groupName = useMemo(
    () => (id: number) =>
      groups.find((group) => group.id === id)?.name ?? `#${id}`,
    [groups]
  )

  const counts = useMemo(
    () => ({
      total: limits.length,
      active: limits.filter((row) => stateOf(row) === 'active').length,
      inactive: limits.filter((row) => stateOf(row) === 'inactive').length,
      blank: limits.filter(isBlankLimit).length,
    }),
    [limits]
  )

  const openWith = (state: LimitState | 'all') => {
    setGroupFilter(state)
    setOpenGroup((current) => current ?? 'shared')
  }

  return (
    <>
      <div className='space-y-3 rounded-lg border p-4'>
        <div className='flex flex-wrap items-start justify-between gap-2'>
          <div className='text-sm font-medium'>{t('Request rate limits')}</div>
          <div className='flex flex-wrap items-center gap-1.5'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => setQueryOpen(true)}
            >
              {t('Rate limit query')}
            </Button>
          </div>
        </div>

        <div className='flex flex-wrap items-center gap-1.5'>
          <FilterChip
            label={t('{{count}} total', { count: counts.total })}
            onClick={() => openWith('all')}
          />
          <FilterChip
            label={t('{{count}} active', { count: counts.active })}
            onClick={() => openWith('active')}
          />
          <FilterChip
            label={t('{{count}} inactive', { count: counts.inactive })}
            onClick={() => openWith('inactive')}
          />
          <FilterChip
            label={`${t('{{count}} not configured', { count: counts.blank })} ⚠`}
            destructive
            onClick={() => openWith('blank')}
          />
        </div>

        <div className='flex flex-col gap-2'>
          {GROUPS.map((group) => {
            const rows = limits.filter(
              (row) => groupOf(row.scope) === group.key
            )
            const range = rangeText(rows, t)
            const blank = rows.filter(isBlankLimit).length
            const inactive = rows.filter((row) => !row.enabled).length
            return (
              <button
                key={group.key}
                type='button'
                onClick={() => {
                  setGroupFilter('all')
                  setOpenGroup(group.key)
                }}
                className='hover:bg-muted/40 flex w-full flex-col gap-2 rounded-lg border p-3 text-left sm:flex-row sm:items-center sm:gap-3'
              >
                <span className='min-w-0 flex-1'>
                  <span className='block text-sm font-medium'>
                    {t(group.label)}
                  </span>
                  <span className='text-muted-foreground mt-0.5 block text-xs'>
                    {t(group.note)}
                  </span>
                </span>
                <span className='shrink-0 text-xs sm:w-64'>
                  <span className='block text-sm font-medium'>
                    {rows.length > 0
                      ? t('{{count}} limits', { count: rows.length })
                      : '-'}
                  </span>
                  <span className='text-muted-foreground mt-0.5 block'>
                    {range ?? '-'}
                  </span>
                  {(blank > 0 || inactive > 0) && (
                    <span className='mt-0.5 flex flex-wrap gap-x-2'>
                      {blank > 0 && (
                        <span className='text-destructive'>
                          {t('{{count}} not configured', { count: blank })} ⚠
                        </span>
                      )}
                      {inactive > 0 && (
                        <span>
                          {t('{{count}} inactive', { count: inactive })}
                        </span>
                      )}
                    </span>
                  )}
                </span>
                <ChevronRight className='text-muted-foreground hidden size-4 shrink-0 sm:block' />
              </button>
            )
          })}
        </div>
      </div>

      {openGroup && (
        <GroupDialog
          group={openGroup}
          initialFilter={groupFilter}
          limits={limits}
          groupName={groupName}
          onClose={() => setOpenGroup(null)}
          onNew={onNew}
          onEdit={onEdit}
          onRequestDelete={setPendingDelete}
        />
      )}

      {queryOpen && (
        <QueryDialog
          limits={limits}
          groups={groups}
          userGroups={userGroups}
          models={models}
          channels={channels}
          groupName={groupName}
          onClose={() => setQueryOpen(false)}
        />
      )}

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => !open && setPendingDelete(null)}
        title={t('Delete limit')}
        desc={t('Delete this rate limit? It stops applying immediately.')}
        destructive
        isLoading={deleting}
        handleConfirm={() => {
          if (pendingDelete) {
            onDelete(pendingDelete.id)
            setPendingDelete(null)
          }
        }}
      />
    </>
  )
}

function FilterChip({
  label,
  onClick,
  destructive,
}: {
  label: string
  onClick: () => void
  destructive?: boolean
}) {
  return (
    <button
      type='button'
      onClick={onClick}
      className={`hover:bg-muted rounded-full border px-2 py-0.5 text-xs${destructive ? ' text-destructive' : ''}`}
    >
      {label}
    </button>
  )
}

type GroupDialogProps = {
  group: LimitGroup
  initialFilter: LimitState | 'all'
  limits: api.RateLimit[]
  groupName: (id: number) => string
  onClose: () => void
  onNew: (scope?: string) => void
  onEdit: (row: api.RateLimit) => void
  onRequestDelete: (row: api.RateLimit) => void
}

function GroupDialog({
  group,
  initialFilter,
  limits,
  groupName,
  onClose,
  onNew,
  onEdit,
  onRequestDelete,
}: GroupDialogProps) {
  const { t } = useTranslation()
  const meta = groupMeta(group)
  const isMobile = useMediaQuery('(max-width: 640px)')
  const [tab, setTab] = useState('all')
  // 外层计数点进来时把状态筛带上
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>(
    initialFilter === 'all' ? [] : [{ id: 'state', value: [initialFilter] }]
  )

  const rows = useMemo(
    () => limits.filter((row) => groupOf(row.scope) === group),
    [limits, group]
  )

  const tabs = useMemo(
    () => [
      'all',
      ...SCOPES.filter((scope) =>
        rows.some((row) => row.scope === scope.value)
      ).map((scope) => scope.value),
    ],
    [rows]
  )

  const tabRows = useMemo(
    () => (tab === 'all' ? rows : rows.filter((row) => row.scope === tab)),
    [rows, tab]
  )

  const columns = useMemo<ColumnDef<api.RateLimit, unknown>[]>(
    () => [
      {
        id: 'target',
        accessorFn: (row) => targetOf(row, t, groupName),
        header: t('Limit target'),
        meta: { label: t('Limit target'), mobileTitle: true },
        cell: ({ row }) => {
          const target = targetOf(row.original, t, groupName)
          return (
            <span className='block truncate' title={target}>
              {target}
            </span>
          )
        },
      },
      {
        id: 'scope',
        accessorFn: (row) => t(scopeShort(row.scope)),
        header: t('Limit type'),
        meta: { label: t('Limit type') },
        cell: ({ row }) => (
          <span className='text-muted-foreground text-[10px]'>
            {t(scopeShort(row.original.scope))}
          </span>
        ),
      },
      {
        id: 'values',
        accessorFn: (row) => limitText(row, t).main,
        header: t('Limit values'),
        meta: { label: t('Limit values') },
        cell: ({ row }) => {
          const { main, window: windowText } = limitText(row.original, t)
          return (
            <>
              <span className='block font-medium'>{main}</span>
              {windowText && (
                <span className='text-muted-foreground block text-[10px]'>
                  {windowText}
                </span>
              )}
            </>
          )
        },
      },
      {
        id: 'state',
        accessorFn: (row) => stateOf(row),
        header: t('Status'),
        meta: { label: t('Status'), mobileBadge: true },
        filterFn: (row, columnId, value: string[]) =>
          value.includes(String(row.getValue(columnId))),
        cell: ({ row }) => {
          const state = stateOf(row.original)
          return (
            <span
              className={`text-[11px]${state === 'blank' ? ' text-destructive' : ''}`}
            >
              {t(stateLabelKey(state))}
              {state === 'blank' && ' ⚠'}
            </span>
          )
        },
      },
      {
        id: 'actions',
        header: t('Actions'),
        meta: { label: t('Actions') },
        cell: ({ row }) => (
          <div className='flex justify-end gap-0.5'>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Edit')}
              onClick={() => onEdit(row.original)}
            >
              <Pencil className='size-4' />
            </Button>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Delete')}
              onClick={() => onRequestDelete(row.original)}
            >
              <Trash2 className='size-4' />
            </Button>
          </div>
        ),
      },
    ],
    [t, groupName, onEdit, onRequestDelete]
  )

  const table = useReactTable({
    data: tabRows,
    columns,
    state: { columnFilters },
    onColumnFiltersChange: setColumnFilters,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getFacetedRowModel: getFacetedRowModel(),
    getFacetedUniqueValues: getFacetedUniqueValues(),
    getRowId: (row) => String(row.id),
  })

  const blank = rows.filter(isBlankLimit).length
  const inactive = rows.filter((row) => !row.enabled).length
  const annotations = [
    blank > 0 ? t('{{count}} not configured', { count: blank }) : '',
    inactive > 0 ? t('{{count}} inactive', { count: inactive }) : '',
  ]
    .filter(Boolean)
    .join(' · ')

  const visibleRows = table.getRowModel().rows
  const cellClass: Record<string, string> = {
    target: 'min-w-0 flex-1',
    scope: 'w-24 shrink-0',
    values: 'w-36 shrink-0',
    state: 'w-24 shrink-0',
    actions: 'flex w-14 shrink-0 justify-end gap-0.5',
  }

  let listNode: React.ReactNode = null
  if (visibleRows.length === 0) {
    listNode = (
      <Empty className='min-h-24'>
        <EmptyHeader>
          <EmptyTitle>{t('No limits match the filter.')}</EmptyTitle>
        </EmptyHeader>
      </Empty>
    )
  } else if (isMobile) {
    listNode = (
      <MobileCardList
        table={table}
        getRowKey={(row) => String(row.original.id)}
      />
    )
  } else {
    listNode = (
      <div className='overflow-hidden rounded-lg border'>
        <div className='bg-muted/40 text-muted-foreground flex items-center gap-2.5 border-b px-2.5 py-1.5 text-[11px]'>
          {table.getVisibleLeafColumns().map((column) => (
            <span
              key={column.id}
              className={cellClass[column.id] ?? 'shrink-0'}
            >
              {typeof column.columnDef.header === 'string'
                ? column.columnDef.header
                : null}
            </span>
          ))}
        </div>
        {visibleRows.map((row) => (
          <div
            key={row.id}
            data-slot='limit-row'
            className='flex items-center gap-2.5 border-b px-2.5 py-1.5 text-xs last:border-b-0'
          >
            {row.getVisibleCells().map((cell) => (
              <span
                key={cell.id}
                className={`${cellClass[cell.column.id] ?? ''} text-xs`}
              >
                {flexRender(cell.column.columnDef.cell, cell.getContext())}
              </span>
            ))}
          </div>
        ))}
      </div>
    )
  }

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>
            {rows.length > 0
              ? t('{{group}} · {{count}} limits', {
                  group: t(meta.label),
                  count: rows.length,
                })
              : t(meta.label)}
          </DialogTitle>
          <DialogDescription>
            {t(meta.note)}
            {annotations && ` · ${annotations}`}
          </DialogDescription>
        </DialogHeader>

        {rows.length === 0 ? (
          <Empty className='min-h-32'>
            <EmptyHeader>
              <EmptyTitle>
                {t('No limits configured in this group yet.')}
              </EmptyTitle>
              <EmptyDescription>
                {t(
                  'Limits add up: a request must pass every limit that matches it'
                )}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className='flex min-w-0 flex-col gap-3'>
            <Tabs value={tab} onValueChange={(value) => setTab(String(value))}>
              <TabsList className='flex h-auto w-full flex-wrap justify-start gap-1'>
                {tabs.map((scope) => {
                  const scoped =
                    scope === 'all'
                      ? rows
                      : rows.filter((row) => row.scope === scope)
                  const dirty = scoped.some((row) => stateOf(row) !== 'active')
                  return (
                    <TabsTrigger key={scope} value={scope}>
                      <span className='whitespace-nowrap'>
                        {scope === 'all' ? t('All') : t(scopeShort(scope))}
                      </span>
                      <Badge variant='outline'>{scoped.length}</Badge>
                      {dirty && <span className='text-destructive'>⚠</span>}
                    </TabsTrigger>
                  )
                })}
              </TabsList>
            </Tabs>

            {/* 弹窗是 portal 出去的，不带页面那层 @container/content，
                默认搜索框的容器查询就会退化成 w-full（换行）；这里补一个容器 */}
            <div className='@container/content'>
              <DataTableToolbar
                table={table}
                searchKey='target'
                searchPlaceholder={t('Search target')}
                hideViewOptions
                filters={[
                  {
                    columnId: 'state',
                    title: t('Status'),
                    options: [
                      { label: t('Active'), value: 'active' },
                      { label: t('Inactive'), value: 'inactive' },
                      { label: t('Not configured'), value: 'blank' },
                    ],
                  },
                ]}
              />
            </div>

            {listNode}

            {visibleRows.length > 0 && (
              <p className='text-muted-foreground text-xs'>
                {t('Matched {{hit}} / {{total}}', {
                  hit: visibleRows.length,
                  total: tabRows.length,
                })}
              </p>
            )}
          </div>
        )}

        <DialogFooter>
          <Button
            variant='outline'
            onClick={() => onNew(tab === 'all' ? undefined : tab)}
          >
            <Plus className='mr-1 size-4' />
            {t('New limit')}
          </Button>
          <Button onClick={onClose}>{t('Close')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

type QueryDialogProps = {
  limits: api.RateLimit[]
  groups: ModelGroup[]
  userGroups: string[]
  models: string[]
  channels: ChannelOption[]
  groupName: (id: number) => string
  onClose: () => void
}

function QueryDialog({
  limits,
  groups,
  userGroups,
  models,
  channels,
  groupName,
  onClose,
}: QueryDialogProps) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<'combination' | 'object'>('combination')

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>{t('Rate limit query')}</DialogTitle>
          <DialogDescription>
            {mode === 'combination'
              ? t('Given one request, see which limits it hits')
              : t(
                  'Given a user, user group, channel or model, see which limits may apply'
                )}
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-wrap items-center gap-1.5'>
          {(
            [
              ['combination', 'Query by combination'],
              ['object', 'Query by object'],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type='button'
              onClick={() => setMode(value)}
              className={
                mode === value
                  ? 'bg-muted rounded-full border px-2.5 py-0.5 text-xs font-medium'
                  : 'hover:bg-muted/60 rounded-full border border-transparent px-2.5 py-0.5 text-xs'
              }
            >
              {t(label)}
            </button>
          ))}
        </div>

        {mode === 'combination' ? (
          <CombinationQuery
            limits={limits}
            groups={groups}
            userGroups={userGroups}
            models={models}
            channels={channels}
            groupName={groupName}
          />
        ) : (
          <ObjectQuery
            limits={limits}
            groups={groups}
            userGroups={userGroups}
            models={models}
            channels={channels}
            groupName={groupName}
          />
        )}

        <DialogFooter>
          <Button onClick={onClose}>{t('Close')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 用户选择：关键字搜索 + 结果列表（沿用编辑弹窗里的做法）。 */
function UserPicker({
  value,
  valueLabel,
  onSelect,
  t,
}: {
  value: number
  valueLabel: string
  onSelect: (id: number, label: string) => void
  t: Translate
}) {
  const [keyword, setKeyword] = useState('')
  const optionsQuery = useQuery({
    queryKey: ['model-groups', 'user-options', keyword],
    queryFn: () => api.searchUserOptions(keyword),
    enabled: keyword.trim() !== '',
    staleTime: 30_000,
  })
  const options = optionsQuery.data ?? []

  return (
    <div className='space-y-1.5'>
      <Input
        className='h-8'
        value={keyword}
        placeholder={t('Search users')}
        onChange={(event) => setKeyword(event.target.value)}
      />
      {value > 0 && (
        <div className='flex items-center gap-2 text-xs'>
          <Badge variant='outline'>{valueLabel}</Badge>
          <button
            type='button'
            className='hover:bg-muted/60 rounded-full border border-transparent px-2 py-0.5'
            onClick={() => onSelect(0, '')}
          >
            {t('Clear filter')}
          </button>
        </div>
      )}
      {options.length > 0 && (
        <ul className='max-h-40 overflow-auto rounded-md border'>
          {options.map((user) => (
            <li key={user.id}>
              <button
                type='button'
                className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                onClick={() => {
                  onSelect(user.id, `#${user.id} ${user.username}`)
                  setKeyword('')
                }}
              >
                {`#${user.id} ${user.username}`}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

type QueryBodyProps = Pick<
  QueryDialogProps,
  'limits' | 'groups' | 'userGroups' | 'models' | 'channels' | 'groupName'
>

function Field({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <div className='min-w-0 space-y-1'>
      <div className='text-muted-foreground text-xs'>{label}</div>
      {children}
    </div>
  )
}

function AnySelect({
  items,
  value,
  onChange,
  display,
}: {
  items: { value: string; label: string }[]
  value: string
  onChange: (value: string) => void
  display: string
}) {
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next) => onChange(String(next))}
    >
      <SelectTrigger>
        <SelectValue>{display}</SelectValue>
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            <span className='whitespace-nowrap'>{item.label}</span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function BucketView({
  title,
  note,
  rows,
  t,
  groupName,
  tag,
  tightest,
}: {
  title: string
  note: string
  rows: api.RateLimit[]
  t: Translate
  groupName: (id: number) => string
  tag?: (row: api.RateLimit) => string
  tightest?: number | null
}) {
  return (
    <div className='overflow-hidden rounded-lg border'>
      <div className='bg-muted/40 px-2 py-1 text-[11px]'>
        {t(title)} · {t(note)}
      </div>
      {rows.length === 0 ? (
        <div className='text-muted-foreground px-2 py-2 text-xs'>
          {t('None')}
        </div>
      ) : (
        rows.map((row) => {
          const { main, window: windowText } = limitText(row, t)
          const extra = tag ? tag(row) : ''
          const mark =
            extra || (tightest && row.rpm === tightest ? t('Tightest') : '')
          return (
            <div
              key={`${title}-${row.id}`}
              className='flex items-center gap-2.5 border-t px-2.5 py-1.5 text-xs'
            >
              <span
                className='min-w-0 flex-1 truncate'
                title={targetOf(row, t, groupName)}
              >
                {targetOf(row, t, groupName)}
              </span>
              <span className='text-muted-foreground w-24 shrink-0 text-[10px]'>
                {t(scopeShort(row.scope))}
              </span>
              <span className='w-36 shrink-0'>
                <span className='block font-medium'>{main}</span>
                {windowText && (
                  <span className='text-muted-foreground block text-[10px]'>
                    {windowText}
                  </span>
                )}
              </span>
              <span className='w-28 shrink-0 text-[11px]'>{mark}</span>
            </div>
          )
        })
      )}
    </div>
  )
}

function CombinationQuery({
  limits,
  groups,
  userGroups,
  models,
  channels,
  groupName,
}: QueryBodyProps) {
  const { t } = useTranslation()
  const [userGroup, setUserGroup] = useState('')
  const [modelGroupId, setModelGroupId] = useState(0)
  const [channelId, setChannelId] = useState(0)
  const [model, setModel] = useState('')
  const [userId, setUserId] = useState(0)
  const [userLabel, setUserLabel] = useState('')

  const assignedQuery = useQuery({
    queryKey: ['model-groups', 'user-group-groups', userGroup],
    queryFn: () => api.getUserGroupModelGroups(userGroup),
    enabled: userGroup !== '',
  })
  const assigned = useMemo(
    () => assignedQuery.data?.data ?? [],
    [assignedQuery.data]
  )

  // 选了渠道就只列该渠道的模型（查询的是"这条渠道上会撞到谁"）；不选就是全站。
  const modelOptions = useMemo(
    () => modelOptionsForChannel(models, channels, channelId),
    [models, channels, channelId]
  )

  const hits = useMemo(
    () =>
      liveLimits(limits).filter((row) => {
        switch (row.scope) {
          case 'user':
            return row.user_id === 0 || row.user_id === userId
          case 'user_group':
            return row.group_name === userGroup
          case 'model_group':
            return (
              row.model_group_id === modelGroupId &&
              assigned.includes(modelGroupId)
            )
          case 'user_model_group':
            return row.user_id === userId && row.model_group_id === modelGroupId
          case 'user_model':
            return row.user_id === userId && row.model_name === model
          case 'user_channel':
            return row.user_id === userId && row.channel_id === channelId
          case 'user_channel_model':
            return (
              row.user_id === userId &&
              row.channel_id === channelId &&
              row.model_name === model
            )
          case 'model':
            return row.model_name === model
          case 'channel':
            return row.channel_id === channelId
          case 'channel_model':
            return row.channel_id === channelId && row.model_name === model
          case 'channel_model_group':
            return (
              row.channel_id === channelId &&
              row.model_group_id === modelGroupId
            )
          default:
            return false
        }
      }),
    [limits, userGroup, modelGroupId, channelId, model, userId, assigned]
  )

  const shared = hits.filter((row) => groupOf(row.scope) === 'shared')
  const mine = hits.filter((row) => groupOf(row.scope) !== 'shared')
  const minRpm = (rows: api.RateLimit[]) =>
    rows.filter((row) => row.rpm > 0).sort((a, b) => a.rpm - b.rpm)[0]?.rpm ??
    null
  const mineMin = minRpm(mine)
  const sharedMin = minRpm(shared)

  const groupNameOf = (id: number) =>
    groups.find((group) => group.id === id)?.name ?? `#${id}`

  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <div className='grid gap-3 sm:grid-cols-2'>
        <Field label={t('User group')}>
          <AnySelect
            items={[
              { value: '', label: t('Any') },
              ...(userGroups.length > 0
                ? userGroups.map((name) => ({ value: name, label: name }))
                : groups.map((group) => ({
                    value: group.name,
                    label: group.name,
                  }))),
            ]}
            value={userGroup}
            onChange={setUserGroup}
            display={userGroup || t('Any')}
          />
        </Field>

        <Field label={t('Model group')}>
          <AnySelect
            items={[
              { value: '0', label: t('Any') },
              ...groups.map((group) => ({
                value: String(group.id),
                label: group.name,
              })),
            ]}
            value={String(modelGroupId)}
            onChange={(value) => setModelGroupId(Number(value) || 0)}
            display={modelGroupId > 0 ? groupNameOf(modelGroupId) : t('Any')}
          />
        </Field>

        <Field label={t('Channel')}>
          <AnySelect
            items={[
              { value: '0', label: t('Any') },
              ...channels.map((channel) => ({
                value: String(channel.id),
                label: `#${channel.id} ${channel.name}`,
              })),
            ]}
            value={String(channelId)}
            onChange={(value) => {
              const nextId = Number(value) || 0
              setChannelId(nextId)
              // 换渠道后原来选的模型可能不在新渠道上，清掉以免查出一份假的组合。
              if (
                model &&
                !modelOptionsForChannel(models, channels, nextId).includes(
                  model
                )
              ) {
                setModel('')
              }
            }}
            display={
              channelId > 0
                ? `#${channelId} ${channels.find((channel) => channel.id === channelId)?.name ?? ''}`
                : t('Any')
            }
          />
        </Field>

        <Field label={t('Model')}>
          <Combobox
            options={modelOptions.map((name) => ({ value: name, label: name }))}
            value={model || null}
            onValueChange={(value) => setModel(value ?? '')}
            placeholder={t('Any')}
            searchPlaceholder={t('Search')}
          />
        </Field>

        <div className='sm:col-span-2'>
          <Field label={t('User')}>
            <UserPicker
              value={userId}
              valueLabel={userLabel}
              onSelect={(id, label) => {
                setUserId(id)
                setUserLabel(label)
              }}
              t={t}
            />
          </Field>
        </div>
      </div>

      <BucketView
        title='Shared'
        note='All requests combined'
        rows={shared}
        groupName={groupName}
        tightest={sharedMin}
        t={t}
      />
      <BucketView
        title='Per user'
        note='Counted per user'
        rows={mine}
        groupName={groupName}
        tightest={mineMin}
        t={t}
      />

      <p className='text-muted-foreground text-xs'>
        {hits.length > 0
          ? t(
              'Effective cap: per user {{mine}}, shared {{shared}} — the tighter one applies',
              {
                mine: mineMin ? `${mineMin} RPM` : '-',
                shared: sharedMin ? `${sharedMin} RPM` : '-',
              }
            )
          : t('No limit matches this combination')}
      </p>
    </div>
  )
}

function ObjectQuery({
  limits,
  groups,
  userGroups,
  models,
  channels,
  groupName,
}: QueryBodyProps) {
  const { t } = useTranslation()
  const [type, setType] = useState<ObjectType>('user_group')
  const [userGroup, setUserGroup] = useState('')
  const [userId, setUserId] = useState(0)
  const [userLabel, setUserLabel] = useState('')
  const [channelId, setChannelId] = useState(0)
  const [model, setModel] = useState('')

  const assignedQuery = useQuery({
    queryKey: ['model-groups', 'user-group-groups', userGroup],
    queryFn: () => api.getUserGroupModelGroups(userGroup),
    enabled: type === 'user_group' && userGroup !== '',
  })
  const assigned = useMemo(
    () => assignedQuery.data?.data ?? [],
    [assignedQuery.data]
  )

  const hits = useMemo(
    () =>
      liveLimits(limits).filter((row) => {
        const inGroup = groupOf(row.scope)
        if (type === 'user_group') {
          if (inGroup === 'shared') return true
          if (row.scope === 'user') return row.user_id === 0
          if (row.scope === 'user_group') return row.group_name === userGroup
          if (row.scope === 'model_group')
            return assigned.includes(row.model_group_id)
          return false
        }
        if (type === 'user') {
          if (inGroup === 'shared') return true
          if (row.scope === 'user')
            return row.user_id === 0 || row.user_id === userId
          return row.user_id === userId
        }
        if (type === 'channel') {
          if (row.channel_id > 0) return row.channel_id === channelId
          return row.scope === 'model'
        }
        if (row.model_name !== '') return row.model_name === model
        return row.scope === 'channel' || row.scope === 'channel_model_group'
      }),
    [limits, type, userGroup, userId, channelId, model, assigned]
  )

  const buckets = [
    {
      title: 'Shared',
      note: 'All requests combined',
      rows: [] as api.RateLimit[],
    },
    {
      title: 'Per user',
      note: 'Counted per user',
      rows: [] as api.RateLimit[],
    },
    {
      title: 'Named users',
      note: 'Named users only',
      rows: [] as api.RateLimit[],
    },
  ]
  for (const row of hits) {
    const inGroup = groupOf(row.scope)
    let bucket = buckets[2]
    if (inGroup === 'shared') bucket = buckets[0]
    else if (inGroup === 'user') bucket = buckets[1]
    bucket.rows.push(row)
  }

  const objectLabel = t(OBJECT_TYPE_LABEL[type])

  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <div className='grid gap-3 sm:grid-cols-2'>
        <Field label={t('Object type')}>
          <AnySelect
            items={(
              ['user_group', 'user', 'channel', 'model'] as ObjectType[]
            ).map((value) => ({ value, label: t(OBJECT_TYPE_LABEL[value]) }))}
            value={type}
            onChange={(value) => setType(value as ObjectType)}
            display={objectLabel}
          />
        </Field>

        <Field label={objectLabel}>
          {type === 'user_group' && (
            <AnySelect
              items={
                userGroups.length > 0
                  ? userGroups.map((name) => ({ value: name, label: name }))
                  : groups.map((group) => ({
                      value: group.name,
                      label: group.name,
                    }))
              }
              value={userGroup}
              onChange={setUserGroup}
              display={userGroup || t('Any')}
            />
          )}
          {type === 'user' && (
            <UserPicker
              value={userId}
              valueLabel={userLabel}
              onSelect={(id, label) => {
                setUserId(id)
                setUserLabel(label)
              }}
              t={t}
            />
          )}
          {type === 'channel' && (
            <AnySelect
              items={channels.map((channel) => ({
                value: String(channel.id),
                label: `#${channel.id} ${channel.name}`,
              }))}
              value={String(channelId)}
              onChange={(value) => setChannelId(Number(value) || 0)}
              display={
                channelId > 0
                  ? `#${channelId} ${channels.find((channel) => channel.id === channelId)?.name ?? ''}`
                  : t('Any')
              }
            />
          )}
          {type === 'model' && (
            <Combobox
              options={models.map((name) => ({ value: name, label: name }))}
              value={model || null}
              onValueChange={(value) => setModel(value ?? '')}
              placeholder={t('Any')}
              searchPlaceholder={t('Search')}
            />
          )}
        </Field>
      </div>

      {buckets.map((bucket) => (
        <BucketView
          key={bucket.title}
          title={bucket.title}
          note={bucket.note}
          rows={bucket.rows}
          groupName={groupName}
          tag={(row) => conditionOf(row, type, t, groupName)}
          t={t}
        />
      ))}

      <p className='text-muted-foreground text-xs'>
        {t(
          'These limits may apply; a request only hits those whose model, channel and model group all match.'
        )}
      </p>
    </div>
  )
}
