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
import { useEffect } from 'react'
import { useForm, useFormContext } from 'react-hook-form'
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
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'


const createRateLimitSchema = () =>
  z.object({
    // IP 维度限流：次数 >= 1，窗口以秒存储（>= 60 秒 = 1 分钟）
    CriticalRateLimitEnable: z.boolean(),
    CriticalRateLimitNum: z.number().min(1).max(100000000),
    CriticalRateLimitDuration: z.number().min(60).max(2147483647),
    GlobalApiRateLimitEnable: z.boolean(),
    GlobalApiRateLimitNum: z.number().min(1).max(100000000),
    GlobalApiRateLimitDuration: z.number().min(60).max(2147483647),
    GlobalWebRateLimitEnable: z.boolean(),
    GlobalWebRateLimitNum: z.number().min(1).max(100000000),
    GlobalWebRateLimitDuration: z.number().min(60).max(2147483647),
  })

type RateLimitFormValues = z.infer<ReturnType<typeof createRateLimitSchema>>

type RateLimitSectionProps = {
  defaultValues: RateLimitFormValues
}

type IpRateLimitEnableField =
  | 'CriticalRateLimitEnable'
  | 'GlobalApiRateLimitEnable'
  | 'GlobalWebRateLimitEnable'

type IpRateLimitNumField =
  | 'CriticalRateLimitNum'
  | 'GlobalApiRateLimitNum'
  | 'GlobalWebRateLimitNum'

type IpRateLimitDurationField =
  | 'CriticalRateLimitDuration'
  | 'GlobalApiRateLimitDuration'
  | 'GlobalWebRateLimitDuration'

// RateLimitGroupFields 渲染一组 IP 维度限流：开关 + 次数 + 时间窗口。
// 时间窗口以「分钟」输入、以「秒」存储（与后端 common 变量及现有环境变量单位一致），
// 保存后立即生效，无需重启。
function RateLimitGroupFields({
  title,
  description,
  enableField,
  numField,
  durationField,
}: {
  title: string
  description: string
  enableField: IpRateLimitEnableField
  numField: IpRateLimitNumField
  durationField: IpRateLimitDurationField
}) {
  const { t } = useTranslation()
  const { control } = useFormContext<RateLimitFormValues>()

  return (
    <div className='space-y-3'>
      <FormField
        control={control}
        name={enableField}
        render={({ field }) => (
          <SettingsSwitchItem>
            <SettingsSwitchContent>
              <FormLabel>{title}</FormLabel>
              <FormDescription>{description}</FormDescription>
            </SettingsSwitchContent>
            <FormControl>
              <Switch checked={field.value} onCheckedChange={field.onChange} />
            </FormControl>
          </SettingsSwitchItem>
        )}
      />
      <div className='grid gap-4 @lg/content:grid-cols-2'>
        <FormField
          control={control}
          name={numField}
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Max requests')}</FormLabel>
              <FormControl>
                <div className='flex items-center gap-2'>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    {...field}
                    onChange={(e) =>
                      field.onChange(parseInt(e.target.value) || 0)
                    }
                  />
                  <span className='text-muted-foreground text-sm'>
                    {t('times')}
                  </span>
                </div>
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={control}
          name={durationField}
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Time window (minutes)')}</FormLabel>
              <FormControl>
                <div className='flex items-center gap-2'>
                  <Input
                    type='number'
                    min={1}
                    step={1}
                    {...field}
                    value={Math.round((field.value / 60) * 100) / 100}
                    onChange={(e) => {
                      const minutes = parseFloat(e.target.value)
                      field.onChange(
                        Number.isNaN(minutes) ? 0 : Math.round(minutes * 60)
                      )
                    }}
                  />
                  <span className='text-muted-foreground text-sm'>
                    {t('minutes')}
                  </span>
                </div>
              </FormControl>
              <FormDescription>
                {t('Shared by all requests behind the same IP')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </div>
  )
}

export function RateLimitSection({ defaultValues }: RateLimitSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const rateLimitSchema = createRateLimitSchema()

  const form = useForm<RateLimitFormValues>({
    resolver: zodResolver(rateLimitSchema),
    mode: 'onChange', // Enable real-time validation
    defaultValues,
  })

  useEffect(() => {
    form.reset(defaultValues)
  }, [defaultValues, form])

  const onSubmit = async (values: RateLimitFormValues) => {
    const updates = Object.entries(values).filter(
      ([key, value]) =>
        value !== defaultValues[key as keyof RateLimitFormValues]
    )

    for (const [key, value] of updates) {
      await updateOption.mutateAsync({ key, value: value ?? '' })
    }
  }

  return (
    <SettingsSection title={t('Rate Limiting')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save rate limits'
          />
          {/* IP 维度限流：与 relay 模型限流不同，按客户端 IP 统计，覆盖敏感操作与整组路由 */}
          <div className='border-border/60 space-y-5 border-t pt-4'>
            <RateLimitGroupFields
              title={t('Critical Rate Limit')}
              description={t(
                'Sensitive operations: login, session refresh, OAuth and purchases'
              )}
              enableField='CriticalRateLimitEnable'
              numField='CriticalRateLimitNum'
              durationField='CriticalRateLimitDuration'
            />
            <RateLimitGroupFields
              title={t('Global API Rate Limit')}
              description={t('Applies to all /api requests')}
              enableField='GlobalApiRateLimitEnable'
              numField='GlobalApiRateLimitNum'
              durationField='GlobalApiRateLimitDuration'
            />
            <RateLimitGroupFields
              title={t('Global Web Rate Limit')}
              description={t('Applies to web page assets and fallback routes')}
              enableField='GlobalWebRateLimitEnable'
              numField='GlobalWebRateLimitNum'
              durationField='GlobalWebRateLimitDuration'
            />
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
