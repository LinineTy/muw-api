// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
import { RateLimitOverview } from './rate-limit-overview'
import { SCOPES } from './rate-limit-meta'
import type { ModelGroup } from './types'

const LEVELS = SCOPES

type Draft = {
  id?: number
  scope: string
  model_group_id: number
  group_name: string
  channel_id: number
  account_id: number
  account_label: string
  model_name: string
  user_id: number
  user_label: string
  rpm: number
  qps: number
  window_seconds: number
  window_total: number
  window_success: number
  concurrency: number
  enabled: boolean
}

const EMPTY: Draft = {
  scope: 'model',
  model_group_id: 0,
  group_name: '',
  channel_id: 0,
  account_id: 0,
  account_label: '',
  model_name: '',
  user_id: 0,
  user_label: '',
  rpm: 0,
  qps: 0,
  window_seconds: 0,
  window_total: 0,
  window_success: 0,
  concurrency: 0,
  enabled: true,
}

const needsModel = (scope: string) =>
  scope === 'model' ||
  scope === 'channel_model' ||
  scope === 'user_model' ||
  scope === 'account_model' ||
  scope === 'user_channel_model'
const needsChannel = (scope: string) =>
  scope === 'channel' ||
  scope === 'channel_model' ||
  scope === 'channel_model_group' ||
  scope === 'user_channel' ||
  scope === 'user_channel_model'
const needsAccount = (scope: string) =>
  scope === 'account' || scope === 'account_model'
const needsGroup = (scope: string) =>
  scope === 'model_group' ||
  scope === 'user_model_group' ||
  scope === 'channel_model_group'
const needsUserGroup = (scope: string) => scope === 'user_group'
const needsUser = (scope: string) =>
  scope === 'user' ||
  scope === 'user_model_group' ||
  scope === 'user_model' ||
  scope === 'user_channel' ||
  scope === 'user_channel_model'
/** 必须点名某个用户（user 维度除外：那里 user_id=0 表示"全部用户"）。 */
const needsExactUser = (scope: string) => needsUser(scope) && scope !== 'user'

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

  const limitsQuery = useQuery({
    queryKey: ['model-groups', 'rate-limits'],
    queryFn: () => api.listRateLimits(),
  })
  const limits = useMemo(() => limitsQuery.data?.data ?? [], [limitsQuery.data])

  const channelsQuery = useQuery({
    queryKey: ['model-groups', 'channel-options'],
    queryFn: () => api.listChannelOptions(),
    staleTime: 5 * 60 * 1000,
  })
  const channels = useMemo(() => channelsQuery.data ?? [], [channelsQuery.data])

  const accountsQuery = useQuery({
    queryKey: ['model-groups', 'account-options'],
    queryFn: () => api.listAccountOptions(),
    staleTime: 5 * 60 * 1000,
  })
  const accounts = useMemo(() => accountsQuery.data ?? [], [accountsQuery.data])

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

  const levelLabel = (scope: string) =>
    t(LEVELS.find((level) => level.value === scope)?.label ?? scope)

  const groupName = (id: number) =>
    groups.find((group) => group.id === id)?.name ?? `#${id}`


  const numberField = (
    label: string,
    key:
      | 'rpm'
      | 'qps'
      | 'window_seconds'
      | 'window_total'
      | 'window_success'
      | 'concurrency'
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

  // 选模型时的可选项：选了渠道就以该渠道的模型为主；没选渠道（如「模型」全站桶、
  // 「模型组」这些本来就不带渠道的层次）取全站渠道的模型并集 —— 之前只接渠道与
  // 组挂载，没选渠道时列表是空的，模型根本选不出来
  // 全站可选模型：所有渠道的模型并集 + 当前模型组挂载的模型。限速查询的模型
  // 下拉读这一份 —— 它不能依赖"当前选中模型组挂了哪些模型"，不选组时那份是空列表。
  const siteModels = useMemo(() => {
    const set = new Set<string>(models)
    for (const channel of channels) {
      for (const model of channel.models ?? []) {
        set.add(model)
      }
    }
    return [...set].sort((a, b) => a.localeCompare(b))
  }, [models, channels])

  const modelOptions = useMemo(() => {
    const set = new Set<string>(models)
    const picked = channels.find((c) => c.id === draft?.channel_id)
    for (const channel of picked ? [picked] : channels) {
      for (const model of channel.models ?? []) {
        set.add(model)
      }
    }
    if (draft?.model_name) set.add(draft.model_name)
    return [...set].sort((a, b) => a.localeCompare(b))
  }, [models, channels, draft?.channel_id, draft?.model_name])

  return (
    <>
      <RateLimitOverview
        limits={limits}
        groups={groups}
        userGroups={userGroups}
        models={siteModels}
        channels={channels}
        onNew={(scope) =>
          setDraft({
            ...EMPTY,
            scope: scope ?? EMPTY.scope,
            model_group_id: groups[0]?.id ?? 0,
            group_name: userGroups[0] ?? '',
          })
        }
        onEdit={(row) =>
          setDraft({
            ...EMPTY,
            ...row,
            user_label: row.user_name ?? '',
            account_label: row.account_name ?? '',
          })
        }
        onDelete={(id) => deleteMutation.mutate(id)}
        deleting={deleteMutation.isPending}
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

                {needsAccount(draft.scope) && (
                  <div className='space-y-1.5'>
                    <Label>{t('Account')}</Label>
                    <Combobox
                      options={accounts.map((account) => ({
                        value: String(account.id),
                        label: `#${account.id} ${account.name}`,
                      }))}
                      value={
                        draft.account_id > 0 ? String(draft.account_id) : null
                      }
                      onValueChange={(value) => {
                        const id = Number(value ?? 0) || 0
                        const picked = accounts.find((a) => a.id === id)
                        setDraft({
                          ...draft,
                          account_id: id,
                          account_label: picked?.name ?? '',
                        })
                      }}
                      placeholder={t('Account')}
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
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        needsExactUser(draft.scope)
                          ? 'This level applies to that user only'
                          : '0 means all users'
                      )}
                    </p>
                  </div>
                )}
              </div>

              <div className='grid gap-4 sm:grid-cols-3'>
                {numberField('RPM', 'rpm')}
                {numberField('QPS', 'qps')}
                {numberField(t('Concurrency limit'), 'concurrency')}
              </div>
              <p className='text-muted-foreground text-xs'>
                {t('0 means no limit')}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Requests in flight at the same time. Over the limit they are rejected immediately.'
                )}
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
    </>
  )
}