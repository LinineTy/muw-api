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
import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useMemo, useRef } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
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
import { Switch } from '@/components/ui/switch'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { parseQuotaFromDollars, quotaUnitsToDollars } from '@/lib/format'

import {
  SettingsControlChildren,
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'

const numericString = z.string().refine((value) => {
  const trimmed = value.trim()
  if (!trimmed) return true
  return !Number.isNaN(Number(trimmed)) && Number(trimmed) >= 0
}, 'Enter a non-negative number or leave empty')

const monitoringSchema = z.object({
  QuotaRemindEnabled: z.boolean(),
  QuotaRemindThreshold: numericString,
})

type MonitoringFormInput = z.input<typeof monitoringSchema>
type MonitoringFormValues = z.output<typeof monitoringSchema>

type FlatMonitoringDefaults = {
  QuotaRemindEnabled: boolean
  // 库里的额度单位
  QuotaRemindThreshold: string
}

type MonitoringSettingsSectionProps = {
  defaultValues: FlatMonitoringDefaults
}

// 页面按显示的货币金额填写，库里存额度单位
const toFormDefaults = (
  defaults: MonitoringSettingsSectionProps['defaultValues']
): MonitoringFormInput => ({
  QuotaRemindEnabled: Boolean(defaults.QuotaRemindEnabled),
  QuotaRemindThreshold: String(
    quotaUnitsToDollars(Number(defaults.QuotaRemindThreshold) || 0)
  ),
})

const normalizeDefaults = (
  defaults: MonitoringSettingsSectionProps['defaultValues']
): MonitoringFormInput => toFormDefaults(defaults)

export function MonitoringSettingsSection({
  defaultValues,
}: MonitoringSettingsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const baselineRef = useRef<MonitoringFormInput>(
    normalizeDefaults(defaultValues)
  )
  const baselineSerializedRef = useRef<string>(
    JSON.stringify(normalizeDefaults(defaultValues))
  )

  const formDefaults = useMemo(
    () => toFormDefaults(defaultValues),
    [defaultValues]
  )

  const form = useForm<MonitoringFormInput, unknown, MonitoringFormValues>({
    resolver: zodResolver(monitoringSchema),
    defaultValues: formDefaults,
  })

  useResetForm(form, formDefaults)

  useEffect(() => {
    const normalized = normalizeDefaults(defaultValues)
    const serialized = JSON.stringify(normalized)
    if (serialized === baselineSerializedRef.current) return
    baselineRef.current = normalized
    baselineSerializedRef.current = serialized
  }, [defaultValues])

  const quotaRemindEnabled = form.watch('QuotaRemindEnabled')
  const tokensOnly = getCurrencyDisplay().meta.kind === 'tokens'

  const onSubmit = async (values: MonitoringFormValues) => {
    const normalized: MonitoringFormInput = {
      QuotaRemindEnabled: values.QuotaRemindEnabled,
      QuotaRemindThreshold: values.QuotaRemindThreshold.trim(),
    }
    const updates: Array<{ key: string; value: string | boolean }> = []

    if (
      normalized.QuotaRemindEnabled !== baselineRef.current.QuotaRemindEnabled
    ) {
      updates.push({
        key: 'QuotaRemindEnabled',
        value: normalized.QuotaRemindEnabled,
      })
    }
    if (
      normalized.QuotaRemindThreshold !==
      baselineRef.current.QuotaRemindThreshold
    ) {
      updates.push({
        key: 'QuotaRemindThreshold',
        value: String(
          parseQuotaFromDollars(Number(normalized.QuotaRemindThreshold || 0))
        ),
      })
    }

    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }

    baselineRef.current = normalized
    baselineSerializedRef.current = JSON.stringify(normalized)
  }

  return (
    <SettingsSection title={t('Monitoring & Alerts')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <SettingsControlGroup>
            <FormField
              control={form.control}
              name='QuotaRemindEnabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Low balance reminder')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Remind users through their chosen notification method when their balance drops below the threshold'
                      )}
                    </FormDescription>
                  </SettingsSwitchContent>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />

            {quotaRemindEnabled && (
              <SettingsControlChildren>
                <FormField
                  control={form.control}
                  name='QuotaRemindThreshold'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        {t('Default reminder threshold')} ({getCurrencyLabel()})
                      </FormLabel>
                      <FormControl>
                        <Input
                          type='number'
                          min={0}
                          step={tokensOnly ? 1 : 0.000001}
                          value={field.value}
                          onChange={(event) =>
                            field.onChange(event.target.value)
                          }
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'The site default. Users can set their own threshold in personal settings.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsControlChildren>
            )}
          </SettingsControlGroup>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
