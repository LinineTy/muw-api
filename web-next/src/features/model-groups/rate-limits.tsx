// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Combobox } from '@/components/ui/combobox'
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
  { value: 'user_group', label: 'User group' },
  { value: 'user_model_group', label: 'User × model group' },
]

const EMPTY_DRAFT = {
  scope: 'model_group',
  model_group_id: 0,
  group_name: '',
  channel_id: 0,
  model_name: '',
  user_id: 0,
  rpm: 0,
  qps: 0,
  window_seconds: 0,
  window_total: 0,
  window_success: 0,
}

type Draft = typeof EMPTY_DRAFT

/** 请求限速：一次请求命中的每条限速各自判定，任一超限回 429。
 *  渠道 × 模型 = 全站共享一个桶（保护上游）；其余按用户各自计数。
 *  RPM/QPS 是总请求的每分钟/每秒上限；窗口档可自定长度，并可只对成功请求计数。 */
export function RateLimits({
  groups,
  userGroups,
}: {
  groups: ModelGroup[]
  userGroups: string[]
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<Draft | null>(null)

  const [userKeyword, setUserKeyword] = useState('')
  const [userPicked, setUserPicked] = useState('')

  const limitsQuery = useQuery({
    queryKey: ['model-groups', 'rate-limits'],
    queryFn: () => api.listRateLimits(),
  })
  const limits = limitsQuery.data?.data ?? []

  const channelsQuery = useQuery({
    queryKey: ['model-groups', 'channel-options'],
    queryFn: () => api.listChannelOptions(),
    staleTime: 5 * 60 * 1000,
  })
  const channels = channelsQuery.data ?? []

  const usersQuery = useQuery({
    queryKey: ['model-groups', 'user-options', userKeyword],
    queryFn: () => api.searchUserOptions(userKeyword),
    enabled: userKeyword.trim().length > 0,
  })
  const userOptions = usersQuery.data ?? []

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
  const scopeLabel = (scope: string) =>
    t(SCOPES.find((s) => s.value === scope)?.label ?? scope)
  const userLabel = (userId: number) => (userId > 0 ? `#${userId}` : t('All users'))

  const target = (row: api.RateLimit) => {
    switch (row.scope) {
      case 'model_group':
        return groupName(row.model_group_id)
      case 'user_group':
        return row.group_name
      case 'channel_model':
        return `#${row.channel_id} · ${row.channel_name ?? ''} · ${row.model_name}`
      case 'user':
        return row.user_id > 0
          ? `#${row.user_id}${row.user_name ? ` · ${row.user_name}` : ''}`
          : t('All users')
      default:
        return `${userLabel(row.user_id)} · ${groupName(row.model_group_id)}`
    }
  }

  const metrics = (row: api.RateLimit) => {
    const parts: string[] = []
    if (row.rpm > 0) parts.push(`RPM ${row.rpm}`)
    if (row.qps > 0) parts.push(`QPS ${row.qps}`)
    return parts.length > 0 ? parts.join(' · ') : '—'
  }

  const windowCell = (row: api.RateLimit) => {
    if (!row.window_seconds) return '—'
    const parts: string[] = []
    if (row.window_total > 0) parts.push(`${t('Requests per window')} ${row.window_total}`)
    if (row.window_success > 0)
      parts.push(`${t('Successful requests per window')} ${row.window_success}`)
    if (parts.length === 0) return '—'
    return `${row.window_seconds}${t('seconds')} · ${parts.join(' · ')}`
  }

  const numberField = (label: string, key: keyof Draft) => (
    <div className='space-y-1.5'>
      <Label>{label}</Label>
      <Input
        type='number'
        min={0}
        value={draft ? (draft[key] as number) : 0}
        onChange={(e) =>
          draft && setDraft({ ...draft, [key]: Number(e.target.value) || 0 })
        }
      />
    </div>
  )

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
              ...EMPTY_DRAFT,
              model_group_id: groups[0]?.id ?? 0,
              group_name: userGroups[0] ?? '',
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
                items={SCOPES.map((s) => ({ value: s.value, label: t(s.label) }))}
                value={draft.scope}
                onValueChange={(value) => setDraft({ ...draft, scope: String(value) })}
              >
                <SelectTrigger className='h-9'>
                  <SelectValue>{scopeLabel(draft.scope)}</SelectValue>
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
                  items={groups.map((g) => ({ value: String(g.id), label: g.name }))}
                  value={String(draft.model_group_id)}
                  onValueChange={(value) =>
                    setDraft({ ...draft, model_group_id: Number(value) })
                  }
                >
                  <SelectTrigger className='h-9'>
                    <SelectValue>{groupName(draft.model_group_id)}</SelectValue>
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

            {draft.scope === 'user_group' && (
              <div className='space-y-1.5'>
                <Label>{t('User group')}</Label>
                {userGroups.length > 0 ? (
                  <Select
                    items={userGroups.map((name) => ({ value: name, label: name }))}
                    value={draft.group_name}
                    onValueChange={(value) =>
                      setDraft({ ...draft, group_name: String(value) })
                    }
                  >
                    <SelectTrigger className='h-9'>
                      <SelectValue>{draft.group_name}</SelectValue>
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      {userGroups.map((name) => (
                        <SelectItem key={name} value={name}>
                          <span className='whitespace-nowrap'>{name}</span>
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Input
                    value={draft.group_name}
                    onChange={(e) => setDraft({ ...draft, group_name: e.target.value })}
                  />
                )}
              </div>
            )}

            {draft.scope === 'channel_model' && (
              <>
                <div className='space-y-1.5'>
                  <Label>{t('Channels')}</Label>
                  <Combobox
                    options={channels.map((c) => ({
                      value: String(c.id),
                      label: `#${c.id} · ${c.name}`,
                    }))}
                    value={draft.channel_id > 0 ? String(draft.channel_id) : null}
                    onValueChange={(value) =>
                      setDraft({
                        ...draft,
                        channel_id: Number(value ?? 0) || 0,
                        model_name: '',
                      })
                    }
                    placeholder={t('Channels')}
                    searchPlaceholder={t('Search')}
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Models')}</Label>
                  <Combobox
                    options={(channels.find((c) => c.id === draft.channel_id)?.models ?? []).map(
                      (m) => ({ value: m, label: m })
                    )}
                    value={draft.model_name || null}
                    onValueChange={(value) =>
                      setDraft({ ...draft, model_name: value ?? '' })
                    }
                    allowCustomValue
                    placeholder={t('Models')}
                    searchPlaceholder={t('Search')}
                  />
                </div>
              </>
            )}

            {(draft.scope === 'user' || draft.scope === 'user_model_group') && (
              <div className='space-y-1.5'>
                <Label>{t('User')}</Label>
                <div className='flex items-center gap-2'>
                  <Badge variant='secondary'>
                    {draft.user_id > 0
                      ? `#${draft.user_id}${userPicked ? ` · ${userPicked}` : ''}`
                      : t('All users')}
                  </Badge>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Remove')}
                    disabled={draft.user_id === 0}
                    onClick={() => {
                      setDraft({ ...draft, user_id: 0 })
                      setUserPicked('')
                    }}
                  >
                    <X className='size-4' />
                  </Button>
                </div>
                <Input
                  value={userKeyword}
                  placeholder={t('Search users')}
                  onChange={(e) => setUserKeyword(e.target.value)}
                />
                {userOptions.length > 0 && (
                  <ul className='max-h-40 overflow-auto rounded-md border'>
                    {userOptions.map((u) => (
                      <li key={u.id}>
                        <button
                          type='button'
                          className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                          onClick={() => {
                            setDraft({ ...draft, user_id: u.id })
                            setUserPicked(u.username)
                            setUserKeyword('')
                          }}
                        >
                          #{u.id} · {u.username}
                          {u.display_name ? ` (${u.display_name})` : ''}
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
                {draft.scope === 'user' && (
                  <p className='text-muted-foreground text-xs'>{t('0 means all users')}</p>
                )}
              </div>
            )}
          </div>

          <div className='grid gap-3 sm:grid-cols-3'>
            {numberField('RPM', 'rpm')}
            {numberField('QPS', 'qps')}
            {numberField(`${t('Window')} (${t('seconds')})`, 'window_seconds')}
            {numberField(t('Requests per window'), 'window_total')}
            {numberField(t('Successful requests per window'), 'window_success')}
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
            cell: (row) => <Badge variant='outline'>{scopeLabel(row.scope)}</Badge>,
          },
          { id: 'target', header: t('Target'), cell: (row) => target(row) },
          {
            id: 'metrics',
            header: t('Request rate limits'),
            className: 'w-40',
            cell: (row) => metrics(row),
          },
          {
            id: 'window',
            header: t('Window'),
            className: 'w-56',
            cell: (row) => windowCell(row),
          },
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
            className: 'w-20 text-right',
            cell: (row) => (
              <Button
                variant='ghost'
                size='icon-sm'
                aria-label={t('Delete')}
                disabled={deleteMutation.isPending}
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
