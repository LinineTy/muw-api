// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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

/** 限制的层次：前两个是**全站共享**的桶（保护上游），其余按用户各自算。 */
const LEVELS = [
  {
    value: 'model',
    label: 'Model (shared bucket)',
    hint: 'All channels of this model share one bucket, to protect upstreams',
  },
  {
    value: 'channel_model',
    label: 'Channel × model (shared bucket)',
    hint: 'That channel serving that model shares one bucket, to protect upstreams',
  },
  {
    value: 'model_group',
    label: 'Model group',
    hint: 'Each user assigned to this model group gets their own bucket',
  },
  {
    value: 'user_group',
    label: 'User group',
    hint: 'Each user in this user group gets their own bucket',
  },
  {
    value: 'user',
    label: 'User (total)',
    hint: 'That user overall, regardless of channel',
  },
  {
    value: 'user_model_group',
    label: 'User × model group',
    hint: 'That user inside that model group',
  },
  {
    value: 'user_channel',
    label: 'User × channel × model',
    hint: 'Adds a stricter limit for that user on that channel for that model',
  },
]

type Draft = {
  id?: number
  scope: string
  model_group_id: number
  group_name: string
  channel_id: number
  model_name: string
  user_id: number
  user_label: string
  rpm: number
  qps: number
  window_seconds: number
  window_total: number
  window_success: number
  enabled: boolean
}

const EMPTY: Draft = {
  scope: 'model',
  model_group_id: 0,
  group_name: '',
  channel_id: 0,
  model_name: '',
  user_id: 0,
  user_label: '',
  rpm: 0,
  qps: 0,
  window_seconds: 0,
  window_total: 0,
  window_success: 0,
  enabled: true,
}

const needsModel = (scope: string) =>
  scope === 'model' || scope === 'channel_model' || scope === 'user_channel'
const needsChannel = (scope: string) =>
  scope === 'channel_model' || scope === 'user_channel'
const needsGroup = (scope: string) =>
  scope === 'model_group' || scope === 'user_model_group'
const needsUserGroup = (scope: string) => scope === 'user_group'
const needsUser = (scope: string) =>
  scope === 'user' || scope === 'user_model_group' || scope === 'user_channel'

export function RateLimits({
  groups,
  userGroups,
  models,
}: {
  groups: ModelGroup[]
  userGroups: string[]
  models: string[]
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<Draft | null>(null)
  const [userKeyword, setUserKeyword] = useState('')
  const [advanced, setAdvanced] = useState(false)
  const [levelFilter, setLevelFilter] = useState('all')
  const [targetKeyword, setTargetKeyword] = useState('')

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
    void queryClient.invalidateQueries({
      queryKey: ['model-groups', 'rate-limits'],
    })

  const saveMutation = useMutation({
    mutationFn: (body: Partial<api.RateLimit>) => api.saveRateLimit(body),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      setDraft(null)
      setUserKeyword('')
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

  const levelLabel = (scope: string) =>
    t(LEVELS.find((level) => level.value === scope)?.label ?? scope)

  const groupName = (id: number) =>
    groups.find((group) => group.id === id)?.name ?? `#${id}`

  const target = (row: api.RateLimit) => {
    const parts: string[] = []
    switch (row.scope) {
      case 'model':
      case 'channel_model':
      case 'user_channel':
        if (row.user_id > 0)
          parts.push(
            `#${row.user_id}${row.user_name ? ` ${row.user_name}` : ''}`
          )
        if (row.channel_id > 0)
          parts.push(
            `#${row.channel_id} ${row.channel_name ?? channels.find((c) => c.id === row.channel_id)?.name ?? ''}`.trim()
          )
        parts.push(row.model_name)
        return parts.join(' · ')
      case 'model_group':
        return groupName(row.model_group_id)
      case 'user_group':
        return row.group_name
      case 'user_model_group':
        return `#${row.user_id}${row.user_name ? ` ${row.user_name}` : ''} · ${groupName(row.model_group_id)}`
      default:
        return row.user_id > 0
          ? `#${row.user_id}${row.user_name ? ` ${row.user_name}` : ''}`
          : t('All users')
    }
  }

  // 筛选：类型（scope）+ 目标文本，大小写不敏感（文本顺带匹配类型标签）
  const filteredLimits = useMemo(() => {
    const keyword = targetKeyword.trim().toLowerCase()
    return limits.filter((row) => {
      if (levelFilter !== 'all' && row.scope !== levelFilter) return false
      if (!keyword) return true
      return (
        target(row).toLowerCase().includes(keyword) ||
        levelLabel(row.scope).toLowerCase().includes(keyword)
      )
    })
  }, [limits, levelFilter, targetKeyword])

  // 紧凑写法：60s · 20次 · 成功10（详细字段在弹窗里）
  const windowText = (row: api.RateLimit) => {
    if (!row.window_seconds) return '—'
    const parts: string[] = [`${row.window_seconds}s`]
    if (row.window_total > 0) parts.push(`${row.window_total}${t('times')}`)
    if (row.window_success > 0)
      parts.push(`${t('successful')}${row.window_success}`)
    return parts.length > 1 ? parts.join(' · ') : '—'
  }

  const numberField = (
    label: string,
    key: 'rpm' | 'qps' | 'window_seconds' | 'window_total' | 'window_success'
  ) => (
    <div className='space-y-1.5'>
      <Label>{label}</Label>
      <Input
        type='number'
        min={0}
        value={draft ? draft[key] : 0}
        onChange={(event) =>
          draft &&
          setDraft({ ...draft, [key]: Number(event.target.value) || 0 })
        }
      />
    </div>
  )

  const activeLevel = LEVELS.find((level) => level.value === draft?.scope)

  // 选模型时的可选项：**选中渠道的模型**优先，加上当前组的挂载模型与已配的那个（也允许手填）
  const modelOptions = useMemo(() => {
    const set = new Set<string>(models)
    for (const model of channels.find((c) => c.id === draft?.channel_id)
      ?.models ?? []) {
      set.add(model)
    }
    if (draft?.model_name) set.add(draft.model_name)
    return [...set].sort((a, b) => a.localeCompare(b))
  }, [models, channels, draft?.channel_id, draft?.model_name])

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
              ...EMPTY,
              model_group_id: groups[0]?.id ?? 0,
              group_name: userGroups[0] ?? '',
            })
          }
        >
          <Plus className='size-4' />
        </Button>
      </div>
      <p className='text-muted-foreground text-sm'>
        {t('Limits add up: a request must pass every limit that matches it')}
      </p>

      <div className='flex flex-col gap-2 sm:flex-row sm:items-center'>
        <Select
          items={[
            { value: 'all', label: t('All') },
            ...LEVELS.map((level) => ({
              value: level.value,
              label: t(level.label),
            })),
          ]}
          value={levelFilter}
          onValueChange={(value) => setLevelFilter(String(value))}
        >
          <SelectTrigger>
            <SelectValue>
              {levelFilter === 'all' ? t('All') : levelLabel(levelFilter)}
            </SelectValue>
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectItem value='all'>
              <span className='whitespace-nowrap'>{t('All')}</span>
            </SelectItem>
            {LEVELS.map((level) => (
              <SelectItem key={level.value} value={level.value}>
                <span className='whitespace-nowrap'>{t(level.label)}</span>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input
          className='sm:flex-1'
          value={targetKeyword}
          placeholder={t('Search')}
          onChange={(event) => setTargetKeyword(event.target.value)}
        />
      </div>

      <StaticDataTable
        data={filteredLimits}
        columns={[
          {
            id: 'level',
            header: t('Level'),
            className: 'w-56',
            cell: (row) => (
              <Badge variant='outline'>{levelLabel(row.scope)}</Badge>
            ),
          },
          { id: 'target', header: t('Target'), cell: (row) => target(row) },
          {
            id: 'rpm',
            header: 'RPM',
            className: 'w-20',
            cell: (row) => row.rpm || '—',
          },
          {
            id: 'qps',
            header: 'QPS',
            className: 'w-20',
            cell: (row) => row.qps || '—',
          },
          {
            id: 'window',
            header: t('Window'),
            className: 'w-32',
            cell: (row) => windowText(row),
          },
          {
            id: 'enabled',
            header: t('Enabled'),
            className: 'w-20',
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
            className: 'w-24 text-right',
            cell: (row) => (
              <div className='flex justify-end gap-1'>
                <Button
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Edit')}
                  onClick={() =>
                    setDraft({
                      ...EMPTY,
                      ...row,
                      user_label: row.user_name ?? '',
                    })
                  }
                >
                  <Pencil className='size-4' />
                </Button>
                <Button
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Delete')}
                  disabled={deleteMutation.isPending}
                  onClick={() => deleteMutation.mutate(row.id)}
                >
                  <Trash2 className='size-4' />
                </Button>
              </div>
            ),
          },
        ]}
      />

      <Dialog
        open={draft !== null}
        onOpenChange={(open) => !open && setDraft(null)}
      >
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>
              {draft?.id ? t('Edit rate limit') : t('New rate limit')}
            </DialogTitle>
          </DialogHeader>

          {draft && (
            <div className='space-y-4'>
              <div className='space-y-1.5'>
                <Label>{t('Level')}</Label>
                <Select
                  items={LEVELS.map((level) => ({
                    value: level.value,
                    label: t(level.label),
                  }))}
                  value={draft.scope}
                  onValueChange={(value) =>
                    setDraft({ ...draft, scope: String(value) })
                  }
                >
                  <SelectTrigger className='w-full'>
                    <SelectValue>{levelLabel(draft.scope)}</SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    {LEVELS.map((level) => (
                      <SelectItem key={level.value} value={level.value}>
                        <span className='whitespace-nowrap'>
                          {t(level.label)}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {activeLevel && (
                  <p className='text-muted-foreground text-xs'>
                    {t(activeLevel.hint)}
                  </p>
                )}
              </div>

              <div className='grid gap-4 sm:grid-cols-2'>
                {needsModel(draft.scope) && (
                  <div className='space-y-1.5'>
                    <Label>{t('Models')}</Label>
                    <Combobox
                      options={modelOptions.map((model) => ({
                        value: model,
                        label: model,
                      }))}
                      value={draft.model_name || null}
                      onValueChange={(value) =>
                        setDraft({ ...draft, model_name: value ?? '' })
                      }
                      allowCustomValue
                      placeholder={t('Models')}
                      searchPlaceholder={t('Search')}
                    />
                  </div>
                )}

                {needsChannel(draft.scope) && (
                  <div className='space-y-1.5'>
                    <Label>{t('Channels')}</Label>
                    <Combobox
                      options={channels.map((channel) => ({
                        value: String(channel.id),
                        label: `#${channel.id} ${channel.name}`,
                      }))}
                      value={
                        draft.channel_id > 0 ? String(draft.channel_id) : null
                      }
                      onValueChange={(value) =>
                        setDraft({
                          ...draft,
                          channel_id: Number(value ?? 0) || 0,
                        })
                      }
                      placeholder={t('Channels')}
                      searchPlaceholder={t('Search')}
                    />
                  </div>
                )}

                {needsGroup(draft.scope) && (
                  <div className='space-y-1.5'>
                    <Label>{t('Model group')}</Label>
                    <Select
                      items={groups.map((group) => ({
                        value: String(group.id),
                        label: group.name,
                      }))}
                      value={String(draft.model_group_id)}
                      onValueChange={(value) =>
                        setDraft({ ...draft, model_group_id: Number(value) })
                      }
                    >
                      <SelectTrigger className='w-full'>
                        <SelectValue>
                          {groupName(draft.model_group_id)}
                        </SelectValue>
                      </SelectTrigger>
                      <SelectContent alignItemWithTrigger={false}>
                        {groups.map((group) => (
                          <SelectItem key={group.id} value={String(group.id)}>
                            <span className='whitespace-nowrap'>
                              {group.name}
                            </span>
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                )}

                {needsUserGroup(draft.scope) && (
                  <div className='space-y-1.5'>
                    <Label>{t('User group')}</Label>
                    <Combobox
                      options={userGroups.map((name) => ({
                        value: name,
                        label: name,
                      }))}
                      value={draft.group_name || null}
                      onValueChange={(value) =>
                        setDraft({ ...draft, group_name: value ?? '' })
                      }
                      allowCustomValue
                      placeholder={t('User group')}
                      searchPlaceholder={t('Search')}
                    />
                  </div>
                )}

                {needsUser(draft.scope) && (
                  <div className='space-y-1.5 sm:col-span-2'>
                    <Label>{t('User')}</Label>
                    <div className='flex items-center gap-2'>
                      <Badge variant='secondary'>
                        {draft.user_id > 0
                          ? `#${draft.user_id}${draft.user_label ? ` ${draft.user_label}` : ''}`
                          : t('All users')}
                      </Badge>
                      <Input
                        className='h-8 flex-1'
                        value={userKeyword}
                        placeholder={t('Search users')}
                        onChange={(event) => setUserKeyword(event.target.value)}
                      />
                    </div>
                    {userOptions.length > 0 && (
                      <ul className='max-h-40 overflow-auto rounded-md border'>
                        {userOptions.map((user) => (
                          <li key={user.id}>
                            <button
                              type='button'
                              className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                              onClick={() => {
                                setDraft({
                                  ...draft,
                                  user_id: user.id,
                                  user_label: user.username,
                                })
                                setUserKeyword('')
                              }}
                            >
                              #{user.id} · {user.username}
                              {user.display_name
                                ? ` (${user.display_name})`
                                : ''}
                            </button>
                          </li>
                        ))}
                      </ul>
                    )}
                    {draft.scope === 'user' && (
                      <p className='text-muted-foreground text-xs'>
                        {t('0 means all users')}
                      </p>
                    )}
                  </div>
                )}
              </div>

              <div className='grid gap-4 sm:grid-cols-2'>
                {numberField('RPM', 'rpm')}
                {numberField('QPS', 'qps')}
              </div>
              <p className='text-muted-foreground text-xs'>
                {t('0 means no limit')}
              </p>

              <div className='space-y-3 rounded-md border p-3'>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='h-7 px-2'
                  onClick={() => setAdvanced((prev) => !prev)}
                >
                  {t('Custom window (optional)')}
                </Button>
                {advanced && (
                  <div className='grid gap-4 sm:grid-cols-3'>
                    {numberField(
                      `${t('Window')} (${t('seconds')})`,
                      'window_seconds'
                    )}
                    {numberField(t('Requests per window'), 'window_total')}
                    {numberField(
                      t('Successful requests per window'),
                      'window_success'
                    )}
                  </div>
                )}
              </div>

              <div className='flex items-center gap-2'>
                <Switch
                  checked={draft.enabled}
                  onCheckedChange={(value) =>
                    setDraft({ ...draft, enabled: Boolean(value) })
                  }
                />
                <Label>{t('Enabled')}</Label>
              </div>
            </div>
          )}

          <DialogFooter>
            <Button variant='ghost' onClick={() => setDraft(null)}>
              {t('Cancel')}
            </Button>
            <Button
              disabled={saveMutation.isPending}
              onClick={() => draft && saveMutation.mutate(draft)}
            >
              {t('Save')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
