/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQuery } from '@tanstack/react-query'
import { Pencil, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { MultiSelect } from '@/components/multi-select'
import { TimeSelect } from '@/components/time-select'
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
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { COMMON_TIMEZONES } from '@/features/pricing/lib/billing-expr'
import { api } from '@/lib/api'

import { SettingsSection } from '../components/settings-section'

type GuardWhen = {
  type: 'time' | 'quota'
  days?: number[]
  from?: string
  to?: string
  timezone?: string
  accounts?: number[]
  used_gte?: number
  release_below?: number
}

type GuardRule = {
  id: string
  enabled: boolean
  /** 作用对象：模型（默认，请求时拦）或渠道（真停用） */
  target?: 'model' | 'channel'
  models?: string[]
  channels?: number[]
  note?: string
  when: GuardWhen
}

type GuardChannelOption = { value: string; label: string }
type GuardAccountOption = { value: string; label: string }

type GuardStatus = {
  id: string
  active: boolean
  until?: string
  used_percent?: string
}

type GuardPayload = {
  rules: GuardRule[]
  status: GuardStatus[]
  models: string[]
}

/** 星期以 Go 的 Weekday 编号为准：0 = 周日。 */
const WEEK_ORDER = [1, 2, 3, 4, 5, 6, 0]
const WEEK_LABEL_KEY: Record<number, string> = {
  0: 'Sun',
  1: 'Mon',
  2: 'Tue',
  3: 'Wed',
  4: 'Thu',
  5: 'Fri',
  6: 'Sat',
}

// crypto.randomUUID 只在安全上下文可用（本地环境是 http://localhost），所以自己拼一个。
const newRuleId = () =>
  `rule-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`

const emptyRule = (): GuardRule => ({
  id: '',
  enabled: true,
  target: 'model',
  models: [],
  channels: [],
  note: '',
  when: {
    type: 'time',
    days: [1, 2, 3, 4, 5],
    from: '14:00',
    to: '18:00',
    timezone: 'Asia/Shanghai',
  },
})

const ruleSummary = (rule: GuardRule, t: (key: string) => string) => {
  const when = rule.when
  if (when.type === 'quota') {
    const accounts = (when.accounts ?? []).map((id) => `#${id}`).join(', ')
    return t(
      'Quota used above {{used}}%, released below {{release}}% ({{accounts}})'
    )
      .replace('{{used}}', String(when.used_gte ?? ''))
      .replace('{{release}}', String(when.release_below ?? ''))
      .replace('{{accounts}}', accounts || t('no account picked'))
  }
  const days = (when.days ?? [])
    .slice()
    .sort((a, b) => a - b)
    .map((day) => t(WEEK_LABEL_KEY[day] ?? String(day)))
    .join(' ')
  return `${days} ${when.from}–${when.to} (${when.timezone || 'Asia/Shanghai'})`
}

export function ModelGuardSection() {
  const { t } = useTranslation()
  const [payload, setPayload] = useState<GuardPayload | null>(null)
  const [draft, setDraft] = useState<GuardRule | null>(null)
  const [saving, setSaving] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<GuardRule | null>(null)

  const load = useCallback(async () => {
    try {
      const res = await api.get('/api/option/model_guard')
      const data = res.data?.data as GuardPayload | undefined
      setPayload({
        rules: data?.rules ?? [],
        status: data?.status ?? [],
        models: data?.models ?? [],
      })
    } catch (error) {
      toast.error((error as Error).message)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const save = async (rules: GuardRule[]) => {
    setSaving(true)
    try {
      await api.put('/api/option/model_guard', { rules })
      toast.success(t('Saved'))
      setDraft(null)
      await load()
    } catch (error) {
      toast.error((error as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const rules = payload?.rules ?? []
  const statusOf = (id: string) => payload?.status.find((s) => s.id === id)

  const channelsQuery = useQuery({
    queryKey: ['model-guard', 'channels'],
    queryFn: async () => {
      const res = await api.get('/api/channel/', {
        params: { p: 1, page_size: 1000 },
      })
      const items = (res.data?.data?.items ?? []) as {
        id: number
        name: string
        status?: number
      }[]
      return items.map((item) => ({
        value: String(item.id),
        label: `#${item.id} ${item.name}`,
      })) as GuardChannelOption[]
    },
    staleTime: 5 * 60 * 1000,
  })
  const channelOptions = channelsQuery.data ?? []

  const accountsQuery = useQuery({
    queryKey: ['model-guard', 'accounts'],
    queryFn: async () => {
      // 账户列表接口单页上限 100，账户多了要翻页；最多翻 10 页（1000 个）够用。
      type AccountRow = {
        account?: { id: number; name: string; coding_plan_provider?: string }
      }
      const rows: AccountRow[] = []
      for (let page = 1; page <= 10; page += 1) {
        const res = await api.get('/api/account/', {
          params: { p: page, page_size: 100 },
        })
        const items = (res.data?.data?.items ?? []) as AccountRow[]
        rows.push(...items)
        const total = Number(res.data?.data?.total ?? rows.length)
        if (rows.length >= total || items.length === 0) break
      }
      return rows
        .map((row) => row.account)
        .filter((account): account is NonNullable<typeof account> => !!account)
        .sort((a, b) => {
          // 有编码套餐的排前面，省得在几百个账户里翻
          const planA = a.coding_plan_provider ? 0 : 1
          const planB = b.coding_plan_provider ? 0 : 1
          if (planA !== planB) return planA - planB
          return a.id - b.id
        })
        .map((account) => ({
          value: String(account.id),
          label: account.coding_plan_provider
            ? `#${account.id} ${account.name} · ${account.coding_plan_provider}`
            : `#${account.id} ${account.name}`,
        })) as GuardAccountOption[]
    },
    staleTime: 5 * 60 * 1000,
  })
  const accountOptions = accountsQuery.data ?? []
  const channelLabel = (id: number) =>
    channelOptions.find((option) => option.value === String(id))?.label ??
    `#${id}`
  const ruleTargetLabel = (rule: GuardRule) =>
    (rule.target ?? 'model') === 'channel'
      ? (rule.channels ?? []).map(channelLabel).join(', ')
      : (rule.models ?? []).join(', ')
  const modelOptions = (payload?.models ?? []).map((name) => ({
    value: name,
    label: name,
  }))

  // 时区是 IANA 名字，容易打错；给常用列表 + 允许自填，当前值一定可选
  const timezoneOptions = useMemo(() => {
    const zones = COMMON_TIMEZONES.map((zone) => ({
      value: zone.value,
      label: zone.value,
    }))
    const current = draft?.when.timezone ?? ''
    if (current && !zones.some((zone) => zone.value === current)) {
      zones.push({ value: current, label: current })
    }
    return zones
  }, [draft?.when.timezone])

  const updateDraft = (patch: Partial<GuardRule>) =>
    setDraft((current) => (current ? { ...current, ...patch } : current))
  const updateWhen = (patch: Partial<GuardWhen>) =>
    setDraft((current) =>
      current ? { ...current, when: { ...current.when, ...patch } } : current
    )

  const commit = async () => {
    if (!draft) return
    const target = draft.target ?? 'model'
    if (target === 'channel') {
      if ((draft.channels ?? []).length === 0) {
        toast.error(t('Pick at least one channel'))
        return
      }
    } else if ((draft.models ?? []).length === 0) {
      toast.error(t('Pick at least one model'))
      return
    }
    if (
      draft.when.type === 'quota' &&
      (draft.when.accounts ?? []).length === 0
    ) {
      toast.error(t('Pick at least one coding plan account'))
      return
    }
    const next = [...rules]
    const index = next.findIndex((rule) => rule.id === draft.id)
    if (index >= 0) next[index] = draft
    else next.push({ ...draft, id: draft.id || newRuleId() })
    await save(next)
  }

  const remove = async (id: string) => {
    await save(rules.filter((rule) => rule.id !== id))
  }

  const toggleRule = async (rule: GuardRule) => {
    await save(
      rules.map((item) =>
        item.id === rule.id ? { ...item, enabled: !item.enabled } : item
      )
    )
  }

  return (
    <SettingsSection title={t('Model auto-disable')}>
      <div className='flex flex-wrap items-start justify-between gap-3'>
        <p className='text-muted-foreground max-w-2xl text-sm'>
          {t(
            'Stop a model or a channel during set hours or when the coding plan runs low. Models are rejected before any upstream call; channels are disabled like a manual stop and restored afterwards.'
          )}
        </p>
        <Button size='sm' onClick={() => setDraft(emptyRule())}>
          {t('New rule')}
        </Button>
      </div>

      <div className='mt-4 flex flex-col gap-2'>
        {rules.length === 0 ? (
          <div className='text-muted-foreground rounded-lg border border-dashed px-4 py-6 text-sm'>
            {t(
              'No rules yet. Add one to stop a model from being used during peak hours.'
            )}
          </div>
        ) : (
          rules.map((rule) => {
            const status = statusOf(rule.id)
            return (
              <div
                key={rule.id}
                className='bg-card flex flex-wrap items-center gap-3 rounded-lg border px-4 py-3'
              >
                <div className='flex min-w-0 flex-1 flex-col gap-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <span className='truncate text-sm font-medium'>
                      {ruleTargetLabel(rule)}
                    </span>
                    {status?.active ? (
                      <Badge variant='destructive'>
                        {status.used_percent
                          ? t('Blocked · used {{percent}}%').replace(
                              '{{percent}}',
                              status.used_percent
                            )
                          : t('Blocked now')}
                      </Badge>
                    ) : (
                      <Badge variant='outline'>{t('Not blocked')}</Badge>
                    )}
                    {!rule.enabled && (
                      <Badge variant='secondary'>{t('Disabled')}</Badge>
                    )}
                  </div>
                  <span className='text-muted-foreground truncate text-xs'>
                    {ruleSummary(rule, t)}
                  </span>
                  {rule.note ? (
                    <span className='text-muted-foreground truncate text-xs'>
                      {rule.note}
                    </span>
                  ) : null}
                  {status?.active && status.until ? (
                    <span className='text-muted-foreground text-xs'>
                      {t('Resumes at {{time}}').replace(
                        '{{time}}',
                        status.until
                      )}
                    </span>
                  ) : null}
                </div>
                <TooltipProvider delay={100}>
                  <div className='flex shrink-0 items-center gap-1'>
                    <Switch
                      checked={rule.enabled}
                      onCheckedChange={() => void toggleRule(rule)}
                    />
                    <Tooltip>
                      <TooltipTrigger
                        render={
                          <Button
                            variant='ghost'
                            size='icon-sm'
                            aria-label={t('Edit')}
                            onClick={() => setDraft(rule)}
                          />
                        }
                      >
                        <Pencil className='size-3.5' />
                      </TooltipTrigger>
                      <TooltipContent>{t('Edit')}</TooltipContent>
                    </Tooltip>
                    <Tooltip>
                      <TooltipTrigger
                        render={
                          <Button
                            variant='ghost'
                            size='icon-sm'
                            aria-label={t('Delete')}
                            onClick={() => setPendingDelete(rule)}
                            className='text-destructive hover:text-destructive'
                          />
                        }
                      >
                        <Trash2 className='size-3.5' />
                      </TooltipTrigger>
                      <TooltipContent>{t('Delete')}</TooltipContent>
                    </Tooltip>
                  </div>
                </TooltipProvider>
              </div>
            )
          })
        )}
      </div>

      <Dialog
        open={draft !== null}
        onOpenChange={(open) => !open && setDraft(null)}
      >
        <DialogContent className='max-w-lg'>
          <DialogHeader>
            <DialogTitle>
              {draft?.id ? t('Edit rule') : t('New rule')}
            </DialogTitle>
          </DialogHeader>
          {draft ? (
            <div className='flex flex-col gap-4'>
              <div className='flex flex-col gap-1.5'>
                <Label>{t('Target')}</Label>
                <Select
                  value={draft.target ?? 'model'}
                  onValueChange={(value) =>
                    updateDraft({ target: value as 'model' | 'channel' })
                  }
                >
                  <SelectTrigger className='w-full'>
                    <SelectValue>
                      {(value: string | null) =>
                        value === 'channel' ? t('Channel') : t('Model')
                      }
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectItem value='model'>{t('Model')}</SelectItem>
                    <SelectItem value='channel'>{t('Channel')}</SelectItem>
                  </SelectContent>
                </Select>
                <p className='text-muted-foreground text-xs'>
                  {(draft.target ?? 'model') === 'channel'
                    ? t(
                        'A channel in the window is disabled the same way as a manual stop, and restored when the window ends.'
                      )
                    : t(
                        'Requests for these models are rejected before any upstream call.'
                      )}
                </p>
              </div>

              {(draft.target ?? 'model') === 'channel' ? (
                <div className='flex flex-col gap-1.5'>
                  <Label>{t('Channels')}</Label>
                  <MultiSelect
                    options={channelOptions}
                    selected={(draft.channels ?? []).map(String)}
                    onChange={(values) =>
                      updateDraft({ channels: values.map(Number) })
                    }
                    placeholder={t('Pick channels')}
                  />
                </div>
              ) : (
                <div className='flex flex-col gap-1.5'>
                  <Label>{t('Models')}</Label>
                  <MultiSelect
                    options={modelOptions}
                    selected={draft.models ?? []}
                    onChange={(models) => updateDraft({ models })}
                    placeholder={t('Pick models')}
                    allowCreate
                  />
                </div>
              )}

              <div className='flex flex-col gap-1.5'>
                <Label>{t('Condition')}</Label>
                <Select
                  value={draft.when.type}
                  onValueChange={(value) =>
                    updateWhen({ type: value as GuardWhen['type'] })
                  }
                >
                  <SelectTrigger className='w-full'>
                    {/* Base UI 的 Value 默认回显原始值（time / quota），这里换成可读文案 */}
                    <SelectValue>
                      {(value: string | null) =>
                        value === 'quota'
                          ? t('Coding plan usage')
                          : t('Time window')
                      }
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectItem value='time'>{t('Time window')}</SelectItem>
                    <SelectItem value='quota'>
                      {t('Coding plan usage')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>

              {draft.when.type === 'time' ? (
                <div className='flex flex-col gap-3'>
                  <div className='flex flex-col gap-1.5'>
                    <Label>{t('Weekdays')}</Label>
                    <div className='flex flex-wrap gap-1.5'>
                      {WEEK_ORDER.map((day) => {
                        const selected = (draft.when.days ?? []).includes(day)
                        return (
                          <Button
                            key={day}
                            type='button'
                            size='sm'
                            variant={selected ? 'default' : 'outline'}
                            onClick={() => {
                              const current = draft.when.days ?? []
                              updateWhen({
                                days: selected
                                  ? current.filter((item) => item !== day)
                                  : [...current, day],
                              })
                            }}
                          >
                            {t(WEEK_LABEL_KEY[day])}
                          </Button>
                        )
                      })}
                    </div>
                  </div>
                  <div className='flex flex-wrap gap-3'>
                    <div className='flex flex-col gap-1.5'>
                      <Label>{t('From')}</Label>
                      <TimeSelect
                        value={draft.when.from ?? ''}
                        onChange={(value) => updateWhen({ from: value })}
                        ariaLabel={t('From')}
                        className='w-28'
                      />
                    </div>
                    <div className='flex flex-col gap-1.5'>
                      <Label>{t('To')}</Label>
                      <TimeSelect
                        value={draft.when.to ?? ''}
                        onChange={(value) => updateWhen({ to: value })}
                        ariaLabel={t('To')}
                        className='w-28'
                      />
                    </div>
                    <div className='flex flex-col gap-1.5'>
                      <Label>{t('Timezone')}</Label>
                      <Combobox
                        aria-label={t('Timezone')}
                        options={timezoneOptions}
                        value={draft.when.timezone || 'Asia/Shanghai'}
                        allowCustomValue
                        onValueChange={(value) =>
                          value !== null && updateWhen({ timezone: value })
                        }
                        className='w-full'
                      />
                    </div>
                  </div>
                </div>
              ) : (
                <div className='flex flex-col gap-3'>
                  <div className='flex flex-col gap-1.5'>
                    <Label>{t('Accounts')}</Label>
                    <MultiSelect
                      options={accountOptions}
                      selected={(draft.when.accounts ?? []).map(String)}
                      onChange={(values) =>
                        updateWhen({ accounts: values.map(Number) })
                      }
                      placeholder={t('Pick coding plan accounts')}
                    />
                    <p className='text-muted-foreground text-xs'>
                      {t(
                        'Usage comes from the coding plan of these accounts; the highest one decides.'
                      )}
                    </p>
                  </div>
                  <div className='grid grid-cols-2 gap-3'>
                    <div className='flex min-w-0 flex-col gap-1.5'>
                      <Label>{t('Used at least (%)')}</Label>
                      <Input
                        type='number'
                        min={1}
                        max={100}
                        value={draft.when.used_gte ?? ''}
                        onChange={(event) =>
                          updateWhen({ used_gte: Number(event.target.value) })
                        }
                      />
                    </div>
                    <div className='flex min-w-0 flex-col gap-1.5'>
                      <Label>{t('Release below (%)')}</Label>
                      <Input
                        type='number'
                        min={0}
                        max={100}
                        value={draft.when.release_below ?? ''}
                        onChange={(event) =>
                          updateWhen({
                            release_below: Number(event.target.value),
                          })
                        }
                      />
                    </div>
                  </div>
                </div>
              )}

              <div className='flex flex-col gap-1.5'>
                <Label>{t('Note')}</Label>
                <Input
                  value={draft.note ?? ''}
                  onChange={(event) =>
                    updateDraft({ note: event.target.value })
                  }
                />
              </div>

              <div className='flex items-center justify-between'>
                <Label>{t('Enabled')}</Label>
                <Switch
                  checked={draft.enabled}
                  onCheckedChange={(enabled) => updateDraft({ enabled })}
                />
              </div>
            </div>
          ) : null}
          <DialogFooter>
            <Button variant='outline' onClick={() => setDraft(null)}>
              {t('Cancel')}
            </Button>
            <Button disabled={saving} onClick={() => void commit()}>
              {t('Save')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => !open && setPendingDelete(null)}
        title={t('Delete Rule')}
        desc={t(
          'Delete the auto-disable rule for {{target}}? This cannot be undone.',
          { target: pendingDelete ? ruleTargetLabel(pendingDelete) : '' }
        )}
        confirmText={t('Delete')}
        destructive
        isLoading={saving}
        handleConfirm={() => {
          if (!pendingDelete) return
          const id = pendingDelete.id
          void remove(id).then(() => setPendingDelete(null))
        }}
      />
    </SettingsSection>
  )
}
