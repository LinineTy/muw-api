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
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { MultiSelect } from '@/components/multi-select'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
  models: string[]
  note?: string
  when: GuardWhen
}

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

// 15 分钟刻度的时间选项（96 条），下拉里直接选，不弹系统时间控件。
const TIME_OPTIONS = Array.from({ length: 96 }, (_, index) => {
  const hours = String(Math.floor(index / 4)).padStart(2, '0')
  const minutes = String((index % 4) * 15).padStart(2, '0')
  return `${hours}:${minutes}`
})

// 存量规则的时间若落在刻度之间（旧数据、接口直接写入），原值补一条，免得下拉里选不回来。
const timeOptionsWith = (value?: string) =>
  value && !TIME_OPTIONS.includes(value)
    ? [...TIME_OPTIONS, value].sort()
    : TIME_OPTIONS

// crypto.randomUUID 只在安全上下文可用（本地环境是 http://localhost），所以自己拼一个。
const newRuleId = () =>
  `rule-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`

const emptyRule = (): GuardRule => ({
  id: '',
  enabled: true,
  models: [],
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
    const accounts = when.accounts?.length
      ? when.accounts.join(', ')
      : t('every account serving these models')
    return t(
      'Quota used above {{used}}%, released below {{release}}% ({{accounts}})'
    )
      .replace('{{used}}', String(when.used_gte ?? ''))
      .replace('{{release}}', String(when.release_below ?? ''))
      .replace('{{accounts}}', accounts)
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
  const modelOptions = (payload?.models ?? []).map((name) => ({
    value: name,
    label: name,
  }))

  const updateDraft = (patch: Partial<GuardRule>) =>
    setDraft((current) => (current ? { ...current, ...patch } : current))
  const updateWhen = (patch: Partial<GuardWhen>) =>
    setDraft((current) =>
      current ? { ...current, when: { ...current.when, ...patch } } : current
    )

  const commit = async () => {
    if (!draft) return
    if (draft.models.length === 0) {
      toast.error(t('Pick at least one model'))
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
            'Stop a model from being served during set hours or when the upstream coding plan runs low. Blocked requests are rejected before any upstream call, with the reason and the resume time.'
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
                      {rule.models.join(', ')}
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
                <div className='flex shrink-0 items-center gap-1'>
                  <Switch
                    checked={rule.enabled}
                    onCheckedChange={() => void toggleRule(rule)}
                  />
                  <Button
                    variant='ghost'
                    size='sm'
                    onClick={() => setDraft(rule)}
                  >
                    {t('Edit')}
                  </Button>
                  <Button
                    variant='ghost'
                    size='sm'
                    onClick={() => void remove(rule.id)}
                  >
                    {t('Delete')}
                  </Button>
                </div>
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
                <Label>{t('Models')}</Label>
                <MultiSelect
                  options={modelOptions}
                  selected={draft.models}
                  onChange={(models) => updateDraft({ models })}
                  placeholder={t('Pick models')}
                />
              </div>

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
                      <Select
                        value={draft.when.from || null}
                        onValueChange={(value) =>
                          updateWhen({ from: String(value) })
                        }
                      >
                        <SelectTrigger className='w-24'>
                          <SelectValue placeholder='--:--' />
                        </SelectTrigger>
                        <SelectContent
                          alignItemWithTrigger={false}
                          className='max-h-64'
                        >
                          {timeOptionsWith(draft.when.from).map((option) => (
                            <SelectItem key={option} value={option}>
                              {option}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='flex flex-col gap-1.5'>
                      <Label>{t('To')}</Label>
                      <Select
                        value={draft.when.to || null}
                        onValueChange={(value) =>
                          updateWhen({ to: String(value) })
                        }
                      >
                        <SelectTrigger className='w-24'>
                          <SelectValue placeholder='--:--' />
                        </SelectTrigger>
                        <SelectContent
                          alignItemWithTrigger={false}
                          className='max-h-64'
                        >
                          {timeOptionsWith(draft.when.to).map((option) => (
                            <SelectItem key={option} value={option}>
                              {option}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                    <div className='flex flex-col gap-1.5'>
                      <Label>{t('Timezone')}</Label>
                      <Input
                        value={draft.when.timezone ?? ''}
                        placeholder='Asia/Shanghai'
                        onChange={(event) =>
                          updateWhen({ timezone: event.target.value })
                        }
                      />
                    </div>
                  </div>
                </div>
              ) : (
                <div className='flex flex-col gap-3'>
                  <div className='flex flex-wrap gap-3'>
                    <div className='flex flex-col gap-1.5'>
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
                    <div className='flex flex-col gap-1.5'>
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
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Usage is taken from the coding plan quota check, which runs every 30 seconds. Leave the account list empty to use every account serving the selected models.'
                    )}
                  </p>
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
    </SettingsSection>
  )
}
