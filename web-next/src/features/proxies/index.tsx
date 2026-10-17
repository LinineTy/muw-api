// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef, SortingState } from '@tanstack/react-table'
import {
  CheckCircle2,
  FlaskConical,
  ListChecks,
  Pencil,
  Plus,
  Radar,
  Trash2,
  XCircle,
  Zap,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTableBulkDeleteActions,
  DataTableColumnHeader,
  DataTablePage,
  useDataTable,
} from '@/components/data-table'
import { ToolbarRefreshButton } from '@/components/data-table/toolbar/toolbar-refresh-button'
import { Dialog } from '@/components/dialog'
import { SectionPageLayout } from '@/components/layout'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  MobileToggleMenu,
  ToggleMenuItem,
  TogglePill,
} from '@/components/ui/responsive-toggle'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatTimestampToDate } from '@/lib/format'

import {
  backfillProxies,
  createProxy,
  deleteProxy,
  getProxy,
  getProxyBackfillTask,
  listProxies,
  testProxy,
  updateProxy,
} from './api'
import { ProbeSettingsDialog } from './components/probe-settings-dialog'
import { ProxyCard } from './components/proxy-card'
import { parseProbeResults } from './probe'
import type { ProxyBackfillSummary, ProxyListItem, ProxyPayload } from './types'

const SCHEMES = ['http', 'https', 'socks5', 'socks5h']
const PROXIES_VIEW_MODE_STORAGE_KEY = 'proxies:view-mode'

const EMPTY_FORM: ProxyPayload = {
  name: '',
  type: 'http',
  host: '',
  port: 0,
  username: '',
  password: '',
  remark: '',
  enabled: true,
}

/** 代理：出口实体化管理（列表默认卡片视图，与账户页一致）。
 *
 *  一条出口一行，账户通过 setting.proxy_id 引用；探测按代理做（一轮一个出口只探一次），
 *  不可达时停用该出口下的全部账户 —— 停用动作仍是账户级，不会连带停渠道。 */
export function Proxies() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [formOpen, setFormOpen] = useState(false)
  const [form, setForm] = useState<ProxyPayload>(EMPTY_FORM)
  const [urlPaste, setUrlPaste] = useState('')
  const [editingId, setEditingId] = useState<number | null>(null)
  const [pendingDelete, setPendingDelete] = useState<ProxyListItem | null>(null)
  const [probeTargetItem, setProbeSourceItem] = useState<ProxyListItem | null>(
    null
  )
  const [backfillPreview, setBackfillPreview] =
    useState<ProxyBackfillSummary | null>(null)
  // 编辑时密码是否已从详情接口拿到明文：没拿到就不能把空串当新密码提交
  const [passwordLoaded, setPasswordLoaded] = useState(false)

  const listQuery = useQuery({ queryKey: ['proxies'], queryFn: listProxies })
  const proxies = listQuery.data ?? []

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['proxies'] })

  const closeForm = () => {
    setFormOpen(false)
    setEditingId(null)
    setForm(EMPTY_FORM)
    setUrlPaste('')
    setPasswordLoaded(false)
  }

  const saveMutation = useMutation({
    mutationFn: async (payload: ProxyPayload) => {
      if (editingId) {
        await updateProxy(editingId, payload)
        return false
      }
      const res = await createProxy(payload)
      return res?.existed === true
    },
    onSuccess: (existed) => {
      toast.success(
        existed ? t('A proxy for this address already exists') : t('Saved')
      )
      closeForm()
      void refresh()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => deleteProxy(id),
    onSuccess: () => {
      toast.success(t('Deleted'))
      setPendingDelete(null)
      void refresh()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const testMutation = useMutation({
    mutationFn: (id: number) => testProxy(id),
    onSuccess: (res) => {
      if (res?.ok) {
        const tcp =
          res.connect_ms !== undefined
            ? `TCP ${res.connect_ok ? '' : '✗'}${res.connect_ms}ms · `
            : ''
        toast.success(
          `${tcp}${t('Reachable')} · ${res.detail}${res.ms ? ` · ${res.ms}ms` : ''} · ${res.target}`
        )
      } else {
        toast.error(`${t('Unreachable')} · ${res?.detail ?? ''}`)
      }
      void refresh()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const backfillSummaryText = (s: ProxyBackfillSummary) =>
    t(
      'Scanned {{scanned}} · create {{created}} · link {{linked}} · reuse {{reused}} · skip {{skipped}} · failed {{failed}}',
      {
        scanned: s.scanned,
        created: s.created,
        linked: s.linked,
        reused: s.reused,
        skipped: s.skipped,
        failed: s.failed,
      }
    )

  // 回填合成一个入口：先干跑（只统计、不写库）→ 数字进确认框 → 确认才真写。
  // 两边都走系统任务框架，所以结果按 task_id 回读；任务很小（扫一遍账户），1 秒一查够用。
  const waitForBackfill = async (taskId: string) => {
    for (let i = 0; i < 30; i++) {
      const task = await getProxyBackfillTask(taskId)
      if (
        task?.status &&
        task.status !== 'pending' &&
        task.status !== 'running'
      ) {
        if (task.status !== 'succeeded') {
          throw new Error(task.error || t('Backfill failed'))
        }
        return task.result ?? null
      }
      await new Promise((resolve) => setTimeout(resolve, 1000))
    }
    throw new Error(t('Backfill task did not finish in time'))
  }

  const backfillMutation = useMutation({
    mutationFn: async (dryRun: boolean) => {
      const queued = await backfillProxies(dryRun)
      if (!queued?.task_id) throw new Error(t('Backfill failed'))
      return waitForBackfill(queued.task_id)
    },
    onSuccess: (summary, dryRun) => {
      if (dryRun) {
        // 没东西可回填就别拿弹窗烦人
        if (!summary || (summary.created === 0 && summary.linked === 0)) {
          toast.info(t('Nothing to backfill - every account is already linked'))
          return
        }
        setBackfillPreview(summary)
        return
      }
      setBackfillPreview(null)
      if (summary) toast.success(backfillSummaryText(summary))
      void refresh()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const startCreate = () => {
    setEditingId(null)
    setForm(EMPTY_FORM)
    setUrlPaste('')
    setFormOpen(true)
  }

  // 编辑必须回填密码：列表接口的 password 是掩码（空串），拿它当归档值提交会把
  // 这条出口的认证清掉。详情接口才回明文；拉不到就不带 password 提交（见 submit）。
  const startEdit = async (item: ProxyListItem) => {
    setEditingId(item.id)
    setUrlPaste('')
    setPasswordLoaded(false)
    setForm({
      name: item.name,
      type: item.type,
      host: item.host,
      port: item.port,
      username: item.username,
      password: '',
      remark: item.remark,
      enabled: item.enabled,
    })
    setFormOpen(true)
    try {
      const full = await getProxy(item.id)
      setForm((prev) =>
        prev.password === ''
          ? { ...prev, password: full?.password ?? '' }
          : prev
      )
      setPasswordLoaded(true)
    } catch {
      // 保持 passwordLoaded=false：提交时不带 password，不会覆盖原密码
    }
  }

  const [batchMode, setBatchMode] = useState(false)
  const [sorting, setSorting] = useState<SortingState>([])

  const submit = () => {
    const payload: ProxyPayload = { ...form }
    if (editingId && !passwordLoaded) {
      // 详情没拉到 ⇒ 表单里的空串只是掩码，别当成"清空密码"写回去
      delete payload.password
    }
    if (urlPaste.trim() !== '' && !editingId) {
      payload.url = urlPaste.trim()
    }
    saveMutation.mutate(payload)
  }

  const columns = useMemo<ColumnDef<ProxyListItem>[]>(
    () => [
      ...(batchMode
        ? [
            {
              id: 'select',
              header: ({ table }) => (
                <Checkbox
                  checked={table.getIsAllPageRowsSelected()}
                  indeterminate={table.getIsSomePageRowsSelected()}
                  onCheckedChange={(value) =>
                    table.toggleAllPageRowsSelected(!!value)
                  }
                  aria-label={t('Select all')}
                  className='translate-y-[2px]'
                />
              ),
              cell: ({ row }) => (
                <Checkbox
                  checked={row.getIsSelected()}
                  onCheckedChange={(value) => row.toggleSelected(!!value)}
                  aria-label={t('Select row')}
                  className='translate-y-[2px]'
                />
              ),
              enableSorting: false,
              enableHiding: false,
              size: 40,
            } satisfies ColumnDef<ProxyListItem>,
          ]
        : []),
      {
        id: 'id',
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('ID')} />
        ),
        accessorFn: (item) => item.id,
        meta: { mobileHidden: true },
        cell: ({ row }) => (
          <TableId value={row.original.id} className='w-[60px]' />
        ),
        size: 80,
      },
      {
        id: 'name',
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Name')} />
        ),
        accessorFn: (item) => item.name || item.host_port,
        cell: ({ row }) => (
          <span className='truncate'>
            {row.original.name || row.original.host_port}
          </span>
        ),
      },
      {
        id: 'status',
        header: ({ column }) => (
          <DataTableColumnHeader column={column} title={t('Status')} />
        ),
        accessorFn: (item) => (item.enabled ? 'enabled' : 'disabled'),
        cell: ({ row }) => (
          <StatusBadge
            label={row.original.enabled ? t('Enabled') : t('Disabled')}
            icon={row.original.enabled ? CheckCircle2 : XCircle}
            variant={row.original.enabled ? 'success' : 'neutral'}
            size='sm'
          />
        ),
        size: 110,
        enableSorting: false,
      },
      {
        id: 'url',
        header: t('Address'),
        accessorFn: (item) => item.url,
        cell: ({ row }) => row.original.url,
      },
      {
        id: 'auth',
        header: t('Auth'),
        accessorFn: (item) => (item.has_auth ? t('Yes') : t('No')),
        cell: ({ row }) => (row.original.has_auth ? t('Yes') : t('No')),
      },
      {
        id: 'refs',
        header: t('Used by'),
        accessorFn: (item) => item.referenced_count,
        cell: ({ row }) => row.original.referenced_count,
      },
      {
        id: 'probe_status',
        header: t('Probe status'),
        accessorFn: (item) => {
          if (item.probe_method === 'tcp') {
            if (!item.last_connect_at) return 'never'
            return item.last_connect_ok ? 'reachable' : 'unreachable'
          }
          if (!item.last_probe_at) return 'never'
          return item.last_probe_ok ? 'reachable' : 'unreachable'
        },
        cell: ({ row }) => {
          const item = row.original
          const results = parseProbeResults(item.probe_results)
          const tcpOnly = item.probe_method === 'tcp'
          const hasReading = tcpOnly
            ? item.last_connect_at > 0
            : item.last_probe_at > 0
          const reachable = tcpOnly ? item.last_connect_ok : item.last_probe_ok
          return (
            <TooltipProvider delay={200}>
              <Tooltip>
                <TooltipTrigger>
                  <span
                    className={
                      hasReading && !reachable ? 'text-destructive' : undefined
                    }
                  >
                    {hasReading
                      ? reachable
                        ? t('Reachable')
                        : t('Unreachable')
                      : t('Never probed')}
                  </span>
                </TooltipTrigger>
                <TooltipContent>
                  {results.length > 0 ? (
                    <div className='space-y-0.5'>
                      {results.map((result) => (
                        <div
                          key={result.target}
                          className='font-mono text-[11px]'
                        >
                          {result.ok ? '✓' : '✗'} {result.ms}ms ·{' '}
                          {result.target}
                        </div>
                      ))}
                    </div>
                  ) : (
                    item.last_error || t('No recent error')
                  )}
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          )
        },
        size: 110,
        enableSorting: false,
      },
      {
        id: 'probe_ms',
        header: t('Latency'),
        accessorFn: (item) =>
          Math.max(item.last_probe_ms ?? 0, item.last_connect_ms ?? 0),
        cell: ({ row }) => {
          const item = row.original
          const tcpOnly = item.probe_method === 'tcp'
          const httpOnly = item.probe_method === 'http'
          const tcp =
            !httpOnly && item.last_connect_at
              ? `${item.last_connect_ok ? '' : '✗'}${item.last_connect_ms}ms`
              : ''
          const http =
            !tcpOnly && item.last_probe_at
              ? `${item.last_probe_ms ? `${item.last_probe_ms}ms` : '—'}`
              : ''
          if (!tcp && !http) {
            return (
              <span className='text-muted-foreground'>{t('Never probed')}</span>
            )
          }
          return (
            <div className='flex flex-col gap-0.5 text-xs'>
              {tcp && (
                <span className='flex items-center gap-1.5'>
                  <span className='text-muted-foreground text-[11px]'>TCP</span>
                  <span>{tcp}</span>
                </span>
              )}
              {http && (
                <span className='flex items-center gap-1.5'>
                  <span className='text-muted-foreground text-[11px]'>
                    HTTP
                  </span>
                  <span>{http}</span>
                </span>
              )}
            </div>
          )
        },
        size: 110,
        enableSorting: false,
      },
      {
        id: 'probe_at',
        header: t('Probed at'),
        accessorFn: (item) =>
          item.probe_method === 'tcp'
            ? item.last_connect_at
            : item.last_probe_at,
        cell: ({ row }) => {
          const item = row.original
          const at =
            item.probe_method === 'tcp'
              ? item.last_connect_at
              : item.last_probe_at
          return at ? (
            formatTimestampToDate(at)
          ) : (
            <span className='text-muted-foreground'>{t('Never probed')}</span>
          )
        },
        size: 140,
        enableSorting: false,
      },
      {
        id: 'actions',
        // 列名要看得见（与账户/渠道/密钥表同一约定），右侧固定：横向滚动时行操作留在右边
        header: () => t('Actions'),
        meta: { pinned: 'right' as const },
        cell: ({ row }) => (
          <div className='flex justify-end gap-1'>
            <TooltipProvider delay={200}>
              <Tooltip>
                <TooltipTrigger>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Probe settings')}
                    onClick={() => setProbeSourceItem(row.original)}
                  >
                    <Radar className='size-4' />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('Probe settings')}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
            <TooltipProvider delay={200}>
              <Tooltip>
                <TooltipTrigger>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => testMutation.mutate(row.original.id)}
                    disabled={testMutation.isPending}
                  >
                    <Zap className='size-4' />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('Probe now')}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
            <TooltipProvider delay={200}>
              <Tooltip>
                <TooltipTrigger>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => void startEdit(row.original)}
                  >
                    <Pencil className='size-4' />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('Edit')}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
            <TooltipProvider delay={200}>
              <Tooltip>
                <TooltipTrigger>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => setPendingDelete(row.original)}
                  >
                    <Trash2 className='size-4' />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('Delete')}</TooltipContent>
              </Tooltip>
            </TooltipProvider>
          </div>
        ),
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [t, testMutation.isPending, batchMode]
  )

  const { table } = useDataTable({
    data: proxies,
    columns,
    enableRowSelection: batchMode,
    sorting,
    onSortingChange: setSorting,
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <Zap className='size-4' aria-hidden='true' />
          <span className='truncate'>{t('Proxies')}</span>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <TogglePill
          id='proxies-batch-mode'
          label={t('Batch Operations')}
          icon={<ListChecks className='text-muted-foreground h-4 w-4' />}
          checked={batchMode}
          onCheckedChange={setBatchMode}
        />
        <Button
          variant='outline'
          size='sm'
          onClick={() => backfillMutation.mutate(true)}
          disabled={backfillMutation.isPending}
        >
          <FlaskConical className='size-4' />
          {t('Proxy backfill')}
        </Button>
        <Button size='sm' onClick={startCreate}>
          <Plus className='size-4' />
          {t('New proxy')}
        </Button>
        <MobileToggleMenu>
          <ToggleMenuItem
            label={t('Batch Operations')}
            icon={<ListChecks className='size-4' />}
            checked={batchMode}
            onCheckedChange={setBatchMode}
          />
        </MobileToggleMenu>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <DataTablePage
          table={table}
          columns={columns}
          isLoading={listQuery.isLoading}
          isFetching={listQuery.isFetching}
          emptyTitle={t('No proxies yet')}
          emptyDescription={t(
            'An exit shared by accounts; probes run once per exit.'
          )}
          skeletonKeyPrefix='proxy-skeleton'
          enableCardView
          viewModeStorageKey={PROXIES_VIEW_MODE_STORAGE_KEY}
          renderCard={(row, { isSelected }) => (
            <ProxyCard row={row} isSelected={isSelected} />
          )}
          cardGridClassName='grid grid-cols-1 gap-3 @md/content:grid-cols-2 @md/content:gap-4 @xl/content:grid-cols-3'
          bulkActions={
            batchMode ? (
              <DataTableBulkDeleteActions
                table={table}
                entityName={t('Proxies')}
                getRowId={(item) => item.id}
                onDelete={(id) => deleteProxy(id)}
              />
            ) : null
          }
          toolbarProps={{
            searchPlaceholder: t('Filter by name or address...'),
            filters: [
              {
                columnId: 'status',
                title: t('Status'),
                options: [
                  { label: t('Enabled'), value: 'enabled' },
                  { label: t('Disabled'), value: 'disabled' },
                ],
                singleSelect: true,
              },
              {
                columnId: 'probe_status',
                title: t('Probe status'),
                options: [
                  { label: t('Reachable'), value: 'reachable' },
                  { label: t('Unreachable'), value: 'unreachable' },
                  { label: t('Never probed'), value: 'never' },
                ],
                singleSelect: true,
              },
            ],
            preActions: (
              <ToolbarRefreshButton
                loading={listQuery.isFetching}
                onClick={() => void refresh()}
              />
            ),
          }}
        />

        <ProbeSettingsDialog
          proxy={probeTargetItem}
          onOpenChange={(open) => {
            if (!open) setProbeSourceItem(null)
          }}
          onSaved={() => void refresh()}
        />

        <Dialog
          open={formOpen}
          onOpenChange={(open) => {
            if (!open) closeForm()
          }}
          title={editingId ? t('Edit proxy') : t('New proxy')}
          description={t(
            'An exit shared by accounts; probes run once per exit.'
          )}
          contentClassName='sm:max-w-2xl'
          contentHeight='auto'
          bodyClassName='space-y-4'
          footer={
            <>
              <Button variant='outline' onClick={closeForm}>
                {t('Cancel')}
              </Button>
              <Button onClick={submit} disabled={saveMutation.isPending}>
                {editingId ? t('Save') : t('Create')}
              </Button>
            </>
          }
        >
          {!editingId && (
            <div className='space-y-1.5'>
              <Label>{t('Paste a proxy URL')}</Label>
              <Input
                value={urlPaste}
                onChange={(e) => setUrlPaste(e.target.value)}
                placeholder='socks5h://user:pass@127.0.0.1:1080'
              />
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {t(
                  'Paste a URL to create the proxy in one go, or fill the fields below.'
                )}
              </p>
            </div>
          )}

          <div className='grid gap-3 sm:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label>{t('Name')}</Label>
              <Input
                value={form.name ?? ''}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Protocol')}</Label>
              <Select
                items={SCHEMES.map((s) => ({ value: s, label: s }))}
                value={form.type ?? 'http'}
                onValueChange={(value) =>
                  setForm({ ...form, type: String(value) })
                }
              >
                <SelectTrigger className='h-9'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {SCHEMES.map((s) => (
                      <SelectItem key={s} value={s}>
                        {s}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Host')}</Label>
              <Input
                value={form.host ?? ''}
                onChange={(e) => setForm({ ...form, host: e.target.value })}
                placeholder='127.0.0.1'
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Port')}</Label>
              <Input
                type='number'
                value={form.port ? String(form.port) : ''}
                onChange={(e) =>
                  setForm({ ...form, port: Number(e.target.value) || 0 })
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Username')}</Label>
              <Input
                value={form.username ?? ''}
                onChange={(e) => setForm({ ...form, username: e.target.value })}
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Password')}</Label>
              <Input
                value={form.password ?? ''}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
              />
            </div>
            <div className='space-y-1.5 sm:col-span-2'>
              <Label>{t('Remark')}</Label>
              <Input
                value={form.remark ?? ''}
                onChange={(e) => setForm({ ...form, remark: e.target.value })}
              />
            </div>
            <div className='flex items-center gap-2 sm:col-span-2'>
              <Switch
                checked={form.enabled ?? true}
                onCheckedChange={(checked) =>
                  setForm({ ...form, enabled: checked })
                }
              />
              <span className='text-sm'>{t('Enabled')}</span>
            </div>
          </div>
        </Dialog>

        <ConfirmDialog
          open={backfillPreview !== null}
          onOpenChange={(open) => {
            if (!open) setBackfillPreview(null)
          }}
          title={t('Proxy backfill')}
          desc={t(
            'The proxy addresses still stored in account settings will be turned into proxy records. Nothing is written until you confirm.'
          )}
          confirmText={t('Run backfill')}
          isLoading={backfillMutation.isPending}
          handleConfirm={() => backfillMutation.mutate(false)}
        >
          {backfillPreview && (
            <div className='text-muted-foreground space-y-1 text-xs leading-relaxed'>
              <p className='text-foreground font-medium tabular-nums'>
                {backfillSummaryText(backfillPreview)}
              </p>
              {backfillPreview.failed > 0 && (
                <p className='text-destructive'>
                  {t('Some addresses could not be parsed and will be skipped.')}
                </p>
              )}
            </div>
          )}
        </ConfirmDialog>

        <ConfirmDialog
          open={pendingDelete !== null}
          onOpenChange={(open) => {
            if (!open) setPendingDelete(null)
          }}
          title={t('Delete proxy')}
          desc={pendingDelete ? pendingDelete.url : ''}
          confirmText={t('Delete')}
          destructive
          handleConfirm={() => {
            if (pendingDelete) deleteMutation.mutate(pendingDelete.id)
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
