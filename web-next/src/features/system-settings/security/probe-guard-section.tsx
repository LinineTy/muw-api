// @muw-owned
/** 测活检测设置：命中判据（窗口、跨模型数、话术长度）、命中动作与通知。 */
import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

// react-hook-form 把点号字段名解析成嵌套路径；落库的 option key 仍是扁平的
// probe_guard_setting.<field>（见 flattenChanged）。
const probeGuardSchema = z.object({
  probe_guard_setting: z.object({
    enabled: z.boolean(),
    window_minutes: z.number().int().min(1),
    min_models: z.number().int().min(2),
    max_prompt_chars: z.number().int().min(4),
    action: z.enum(['tag', 'disable']),
    notify_root: z.boolean(),
    cooldown_minutes: z.number().int().min(0),
    cadence_enabled: z.boolean(),
    cadence_min_span_minutes: z.number().int().min(1),
    cadence_max_gap_minutes: z.number().int().min(1),
    cadence_min_requests: z.number().int().min(1),
    cadence_max_distinct_prompts: z.number().int().min(1),
    cadence_max_models: z.number().int().min(1),
  }),
})

type ProbeGuardFormInput = z.input<typeof probeGuardSchema>
type ProbeGuardFormValues = z.output<typeof probeGuardSchema>

export type FlatProbeGuardDefaults = {
  'probe_guard_setting.enabled': boolean
  'probe_guard_setting.window_minutes': number
  'probe_guard_setting.min_models': number
  'probe_guard_setting.max_prompt_chars': number
  'probe_guard_setting.action': string
  'probe_guard_setting.notify_root': boolean
  'probe_guard_setting.cooldown_minutes': number
  'probe_guard_setting.cadence_enabled': boolean
  'probe_guard_setting.cadence_min_span_minutes': number
  'probe_guard_setting.cadence_max_gap_minutes': number
  'probe_guard_setting.cadence_min_requests': number
  'probe_guard_setting.cadence_max_distinct_prompts': number
  'probe_guard_setting.cadence_max_models': number
}

type ProbeGuardSectionProps = { defaultValues: FlatProbeGuardDefaults }

const buildFormDefaults = (
  defaults: FlatProbeGuardDefaults
): ProbeGuardFormInput => ({
  probe_guard_setting: {
    enabled: defaults['probe_guard_setting.enabled'],
    window_minutes: defaults['probe_guard_setting.window_minutes'],
    min_models: defaults['probe_guard_setting.min_models'],
    max_prompt_chars: defaults['probe_guard_setting.max_prompt_chars'],
    action:
      defaults['probe_guard_setting.action'] === 'disable' ? 'disable' : 'tag',
    notify_root: defaults['probe_guard_setting.notify_root'],
    cooldown_minutes: defaults['probe_guard_setting.cooldown_minutes'],
    cadence_enabled: defaults['probe_guard_setting.cadence_enabled'],
    cadence_min_span_minutes:
      defaults['probe_guard_setting.cadence_min_span_minutes'],
    cadence_max_gap_minutes:
      defaults['probe_guard_setting.cadence_max_gap_minutes'],
    cadence_min_requests: defaults['probe_guard_setting.cadence_min_requests'],
    cadence_max_distinct_prompts:
      defaults['probe_guard_setting.cadence_max_distinct_prompts'],
    cadence_max_models: defaults['probe_guard_setting.cadence_max_models'],
  },
})

/** 只提交改动过的键（逐项 PUT），别把没动过的值一起回写。 */
function flattenChanged(
  values: ProbeGuardFormValues,
  defaults: FlatProbeGuardDefaults
): { key: string; value: string | number | boolean }[] {
  const next = values.probe_guard_setting
  const current: FlatProbeGuardDefaults = {
    'probe_guard_setting.enabled': next.enabled,
    'probe_guard_setting.window_minutes': next.window_minutes,
    'probe_guard_setting.min_models': next.min_models,
    'probe_guard_setting.max_prompt_chars': next.max_prompt_chars,
    'probe_guard_setting.action': next.action,
    'probe_guard_setting.notify_root': next.notify_root,
    'probe_guard_setting.cooldown_minutes': next.cooldown_minutes,
    'probe_guard_setting.cadence_enabled': next.cadence_enabled,
    'probe_guard_setting.cadence_min_span_minutes':
      next.cadence_min_span_minutes,
    'probe_guard_setting.cadence_max_gap_minutes': next.cadence_max_gap_minutes,
    'probe_guard_setting.cadence_min_requests': next.cadence_min_requests,
    'probe_guard_setting.cadence_max_distinct_prompts':
      next.cadence_max_distinct_prompts,
    'probe_guard_setting.cadence_max_models': next.cadence_max_models,
  }
  return (Object.keys(current) as (keyof FlatProbeGuardDefaults)[])
    .filter((key) => current[key] !== defaults[key])
    .map((key) => ({ key, value: current[key] }))
}

export function ProbeGuardSection({ defaultValues }: ProbeGuardSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<ProbeGuardFormInput, unknown, ProbeGuardFormValues>({
    resolver: zodResolver(probeGuardSchema),
    mode: 'onChange',
    defaultValues: buildFormDefaults(defaultValues),
  })

  useEffect(() => {
    form.reset(buildFormDefaults(defaultValues))
  }, [defaultValues, form])

  const onSubmit = async (values: ProbeGuardFormValues) => {
    for (const { key, value } of flattenChanged(values, defaultValues)) {
      await updateOption.mutateAsync({ key, value })
    }
  }

  const actionOptions = [
    { value: 'tag', label: t('Tagged') },
    { value: 'disable', label: t('Disable user') },
  ]

  return (
    <SettingsSection title={t('Probe Guard')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save probe guard'
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.enabled'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between gap-4 rounded-xl border p-4'>
                <div className='space-y-1'>
                  <FormLabel>{t('Enabled')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Flag requests that repeat one very short prompt across many models. Hits are only recorded for review; nothing is changed unless the action below says so.'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.window_minutes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Window')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Minutes of the sliding window used to group identical prompts.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.min_models'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Distinct models')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={2}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'How many distinct models the same prompt must reach inside the window before it is flagged.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.max_prompt_chars'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Max prompt length')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={4}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Prompts longer than this are ignored, so translations and agent prompts never match.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.action'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Action')}</FormLabel>
                <FormControl>
                  <Select
                    items={actionOptions}
                    value={field.value}
                    onValueChange={(value) => field.onChange(String(value))}
                  >
                    <SelectTrigger className='w-56'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {actionOptions.map((option) => (
                          <SelectItem key={option.value} value={option.value}>
                            <span className='whitespace-nowrap'>
                              {option.label}
                            </span>
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </FormControl>
                <FormDescription>
                  {t(
                    'What happens on a hit. Tagged only records it for review; disabling the account also cuts its access.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cooldown_minutes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Cooldown (minutes)')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={0}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Minutes before the same prompt from the same user can be flagged again.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_enabled'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between gap-4 rounded-xl border p-4 sm:col-span-2'>
                <div className='space-y-1'>
                  <FormLabel>{t('Cadence detection')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Flags accounts that keep calling on a machine-like rhythm for hours: one or two models, a handful of prompts, barely any streaming.'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_min_span_minutes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Minimum continuous span (minutes)')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_max_gap_minutes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Maximum idle gap (minutes)')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_min_requests'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Minimum requests')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_max_distinct_prompts'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Maximum distinct prompts')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.cadence_max_models'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Maximum models')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    className='w-32'
                    {...field}
                    onChange={(e) =>
                      field.onChange(Number.parseInt(e.target.value) || 0)
                    }
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='probe_guard_setting.notify_root'
            render={({ field }) => (
              <FormItem className='flex flex-row items-center justify-between gap-4 rounded-xl border p-4'>
                <div className='space-y-1'>
                  <FormLabel>{t('Notify the root user')}</FormLabel>
                  <FormDescription>
                    {t('Send a site notification on every hit.')}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
