// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import {
  FlaskConical,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  Zap,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
  listProxies,
  testProxy,
  updateProxy,
} from './api'
import { ProxyCard } from './components/proxy-card'
import type { ProxyListItem, ProxyPayload } from './types'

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
      if (res?.ok) toast.success(`${t('Reachable')} · ${res.detail}`)
      else toast.error(`${t('Unreachable')} · ${res?.detail ?? ''}`)
      void refresh()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const backfillMutation = useMutation({
    mutationFn: (dryRun: boolean) => backfillProxies(dryRun),
    onSuccess: (_res, dryRun) =>
      toast.success(
        dryRun
          ? t('Preview queued - check the system task history')
          : t('Backfill queued - check the system task history')
      ),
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

  const probeLabel = (item: ProxyListItem) => {
    if (!item.last_probe_at) return t('Never probed')
    const when = formatTimestampToDate(item.last_probe_at)
    return item.last_probe_ok
      ? `${t('Reachable')} · ${when}`
      : `${t('Unreachable')} · ${when}`
  }

  const columns = useMemo<ColumnDef<ProxyListItem>[]>(
    () => [
      {
        id: 'name',
        header: t('Name'),
        cell: ({ row }) => (
          <span className='inline-flex items-center gap-2'>
            <span className='truncate'>
              {row.original.name || row.original.host_port}
            </span>
            {!row.original.enabled && (
              <Badge variant='outline'>{t('Disabled')}</Badge>
            )}
          </span>
        ),
      },
      {
        id: 'url',
        header: t('Address'),
        cell: ({ row }) => row.original.url,
      },
      {
        id: 'auth',
        header: t('Auth'),
        cell: ({ row }) => (row.original.has_auth ? t('Yes') : t('No')),
      },
      {
        id: 'refs',
        header: t('Used by'),
        cell: ({ row }) => row.original.referenced_count,
      },
      {
        id: 'probe',
        header: t('Last probe'),
        cell: ({ row }) => (
          <TooltipProvider delay={200}>
            <Tooltip>
              <TooltipTrigger>
                <span
                  className={
                    row.original.last_probe_at && !row.original.last_probe_ok
                      ? 'text-destructive'
                      : undefined
                  }
                >
                  {probeLabel(row.original)}
                </span>
              </TooltipTrigger>
              <TooltipContent>
                {row.original.last_error || t('No recent error')}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        ),
      },
      {
        id: 'actions',
        header: '',
        cell: ({ row }) => (
          <div className='flex items-center gap-1'>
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
    [t, testMutation.isPending]
  )

  const { table } = useDataTable({ data: proxies, columns })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <Zap className='size-4' aria-hidden='true' />
          <span className='truncate'>{t('Proxies')}</span>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          size='sm'
          onClick={() => backfillMutation.mutate(true)}
          disabled={backfillMutation.isPending}
        >
          <FlaskConical className='size-4' />
          {t('Backfill preview')}
        </Button>
        <Button
          variant='outline'
          size='sm'
          onClick={() => backfillMutation.mutate(false)}
          disabled={backfillMutation.isPending}
        >
          {t('Run backfill')}
        </Button>
        <Button variant='ghost' size='icon-sm' onClick={() => void refresh()}>
          <RefreshCw className='size-4' />
        </Button>
        <Button size='sm' onClick={startCreate}>
          <Plus className='size-4' />
          {t('New proxy')}
        </Button>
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
          cardGridClassName='columns-1 gap-3 @md/content:columns-2 @md/content:gap-4 @xl/content:columns-3 [&>*]:mb-3 [&>*]:break-inside-avoid @md/content:[&>*]:mb-4'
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
