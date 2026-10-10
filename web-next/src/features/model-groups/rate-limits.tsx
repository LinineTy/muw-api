// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import * as api from './api'
import type { ModelGroup } from './types'

const SCOPES = [
  { value: 'model_group', label: 'Model group' },
  { value: 'channel_model', label: 'Channel × model' },
  { value: 'user', label: 'User' },
  { value: 'user_model_group', label: 'User × model group' },
]

/** 请求限速：四层取最严（各指标取最小非零值）。
 *  渠道 × 模型那一层是**全站共享一个桶**（保护上游）；其余按用户各自计数。
 *  QPS = 每秒固定窗（同一秒第 N+1 条就掐），RPM = 每分钟；超限回 429。 */
export function RateLimits({ groups }: { groups: ModelGroup[] }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<{
    scope: string
    model_group_id: number
    channel_id: number
    model_name: string
    user_id: number
    rpm: number
    qps: number
  } | null>(null)

  const limitsQuery = useQuery({
    queryKey: ['model-groups', 'rate-limits'],
    queryFn: () => api.listRateLimits(),
  })
  const limits = limitsQuery.data?.data ?? []

  const refresh = () =>
    void queryClient.invalidateQueries({ queryKey: ['model-groups', 'rate-limits'] })

  const saveMutation = useMutation({
    mutationFn: (body: Partial<api.RateLimit>) => api.saveRateLimit(body),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      setDraft(null)
      refresh()
    },
    onError: () => toast.error(t('Request failed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.deleteRateLimit(id),
    onSuccess: () => refresh(),
    onError: () => toast.error(t('Request failed')),
  })

  const toggleMutation = useMutation({
    mutationFn: (row: api.RateLimit) =>
      api.saveRateLimit({ ...row, enabled: !row.enabled }),
    onSuccess: () => refresh(),
    onError: () => toast.error(t('Request failed')),
  })

  const groupName = (id: number) => groups.find((g) => g.id === id)?.name ?? `#${id}`
  const target = (row: api.RateLimit) => {
    switch (row.scope) {
      case 'model_group':
        return groupName(row.model_group_id)
      case 'channel_model':
        return `#${row.channel_id} · ${row.model_name}`
      case 'user':
        return `#${row.user_id}`
      default:
        return `#${row.user_id} · ${groupName(row.model_group_id)}`
    }
  }

  return (
    <div className='space-y-3 rounded-lg border p-4'>
      <div className='flex items-center justify-between'>
        <div className='text-sm font-medium'>{t('Request rate limits')}</div>
        <Button
          variant='ghost'
          size='icon-sm'
          aria-label={t('New')}
          onClick={() =>
            setDraft({
              scope: 'model_group',
              model_group_id: groups[0]?.id ?? 0,
              channel_id: 0,
              model_name: '',
              user_id: 0,
              rpm: 0,
              qps: 0,
            })
          }
        >
          <Plus className='size-4' />
        </Button>
      </div>

      {draft && (
        <div className='space-y-3 rounded-md border p-3'>
          <div className='grid gap-3 sm:grid-cols-3'>
            <div className='space-y-1.5'>
              <Label>{t('Scope')}</Label>
              <Select
                items={SCOPES.map((s) => ({
                  value: s.value,
                  label: t(s.label),
                }))}
                value={draft.scope}
                onValueChange={(value) => setDraft({ ...draft, scope: String(value) })}
              >
                <SelectTrigger className='h-9'>
                  <SelectValue>
                    {t(
                      SCOPES.find((s) => s.value === draft.scope)?.label ??
                        draft.scope
                    )}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  {SCOPES.map((s) => (
                    <SelectItem key={s.value} value={s.value}>
                      <span className='whitespace-nowrap'>{t(s.label)}</span>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            {(draft.scope === 'model_group' || draft.scope === 'user_model_group') && (
              <div className='space-y-1.5'>
                <Label>{t('Model group')}</Label>
                <Select
                  items={groups.map((g) => ({
                    value: String(g.id),
                    label: g.name,
                  }))}
                  value={String(draft.model_group_id)}
                  onValueChange={(value) =>
                    setDraft({ ...draft, model_group_id: Number(value) })
                  }
                >
                  <SelectTrigger className='h-9'>
                    <SelectValue>
                      {groups.find((g) => g.id === draft.model_group_id)?.name ??
                        `#${draft.model_group_id}`}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    {groups.map((g) => (
                      <SelectItem key={g.id} value={String(g.id)}>
                        <span className='whitespace-nowrap'>{g.name}</span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}

            {draft.scope === 'channel_model' && (
              <>
                <div className='space-y-1.5'>
                  <Label>{t('Channel ID')}</Label>
                  <Input
                    type='number'
                    value={draft.channel_id}
                    onChange={(e) =>
                      setDraft({ ...draft, channel_id: Number(e.target.value) })
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Model name')}</Label>
                  <Input
                    value={draft.model_name}
                    onChange={(e) =>
                      setDraft({ ...draft, model_name: e.target.value })
                    }
                  />
                </div>
              </>
            )}

            {(draft.scope === 'user' || draft.scope === 'user_model_group') && (
              <div className='space-y-1.5'>
                <Label>{t('User ID')}</Label>
                <Input
                  type='number'
                  value={draft.user_id}
                  onChange={(e) => setDraft({ ...draft, user_id: Number(e.target.value) })}
                />
              </div>
            )}

            <div className='space-y-1.5'>
              <Label>{t('RPM')}</Label>
              <Input
                type='number'
                value={draft.rpm}
                onChange={(e) => setDraft({ ...draft, rpm: Number(e.target.value) })}
              />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('QPS')}</Label>
              <Input
                type='number'
                value={draft.qps}
                onChange={(e) => setDraft({ ...draft, qps: Number(e.target.value) })}
              />
            </div>
          </div>
          <div className='flex justify-end gap-2'>
            <Button variant='ghost' onClick={() => setDraft(null)}>
              {t('Cancel')}
            </Button>
            <Button
              disabled={saveMutation.isPending}
              onClick={() => saveMutation.mutate({ ...draft, enabled: true })}
            >
              {t('Save')}
            </Button>
          </div>
        </div>
      )}

      <StaticDataTable
        data={limits}
        columns={[
          {
            id: 'scope',
            header: t('Scope'),
            className: 'w-40',
            cell: (row) => (
              <Badge variant='outline'>
                {t(SCOPES.find((s) => s.value === row.scope)?.label ?? row.scope)}
              </Badge>
            ),
          },
          { id: 'target', header: t('Target'), cell: (row) => target(row) },
          { id: 'rpm', header: t('RPM'), className: 'w-24', cell: (row) => row.rpm || '—' },
          { id: 'qps', header: t('QPS'), className: 'w-24', cell: (row) => row.qps || '—' },
          {
            id: 'enabled',
            header: t('Enabled'),
            className: 'w-24',
            cell: (row) => (
              <Switch
                checked={row.enabled}
                disabled={toggleMutation.isPending}
                onCheckedChange={() => toggleMutation.mutate(row)}
              />
            ),
          },
          {
            id: 'actions',
            header: t('Actions'),
            className: 'w-16 text-right',
            cell: (row) => (
              <Button
                variant='ghost'
                size='icon-sm'
                aria-label={t('Delete')}
                onClick={() => deleteMutation.mutate(row.id)}
              >
                <Trash2 className='size-4' />
              </Button>
            ),
          },
        ]}
      />
    </div>
  )
}
