import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsCard } from '../components/settings-card'
import { SettingsSwitchField } from '../components/settings-form-layout'
import { safeNumberFieldProps } from '../utils/numeric-field'
import type { RoutingPolicyFormValues } from './routing-form'

export function RetrySection() {
  const { t } = useTranslation()
  const form = useFormContext<RoutingPolicyFormValues>()
  return (
    <>
      <SettingsCard title={t('Retry budget')} className='shadow-none'>
        <div className='space-y-4'>
          <FormField
            control={form.control}
            name='RetryTimes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Maximum retries')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={0}
                    max={99}
                    step={1}
                    {...safeNumberFieldProps(field)}
                  />
                </FormControl>
                <FormDescription>
                  {t('Excludes the first attempt. Counted per group.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='AutomaticRetryStatusCodes'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Auto-retry status codes')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    placeholder={t('e.g. 401, 403, 429, 500-599')}
                  />
                </FormControl>
                <FormDescription>
                  {t('2xx, 504 and 524 are always excluded.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>
      </SettingsCard>
      <SettingsCard title={t('Rate-limit cooldown')} className='shadow-none'>
        <div className='space-y-4'>
          <FormField
            control={form.control}
            name='ChannelCooldownEnabled'
            render={({ field }) => (
              <SettingsSwitchField
                controlId='ChannelCooldownEnabled'
                checked={field.value}
                onCheckedChange={field.onChange}
                label={t('Cool down rate-limited channels')}
                description={t(
                  'A channel that keeps returning 429 is skipped inside its own priority tier for a while. The priority order (primary → backup → fallback) stays unchanged.'
                )}
              />
            )}
          />
          <div className='grid gap-4 @md/content:grid-cols-2'>
            <FormField
              control={form.control}
              name='ChannelCooldownThreshold'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>
                    {t('Consecutive 429s before cooling down')}
                  </FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={100}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='ChannelCooldownSeconds'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Cooldown duration (seconds)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={3600}
                      step={1}
                      {...safeNumberFieldProps(field)}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>
        </div>
      </SettingsCard>
      <SettingsCard
        title={t('Rate-limit retry backoff')}
        className='shadow-none'
      >
        <div className='space-y-4'>
          <FormField
            control={form.control}
            name='RateLimitRetryBackoffEnabled'
            render={({ field }) => (
              <SettingsSwitchField
                controlId='RateLimitRetryBackoffEnabled'
                checked={field.value}
                onCheckedChange={field.onChange}
                label={t('Wait before retrying a rate-limited request')}
                description={t(
                  'Starts at the base delay and doubles on each retry, capped at the maximum. Jitter spreads retries that started at the same time.'
                )}
              />
            )}
          />
          <div className='grid gap-4 @md/content:grid-cols-3'>
            {(
              [
                {
                  name: 'RateLimitRetryBackoffBaseMS',
                  label: t('Base delay (ms)'),
                  max: 60000,
                },
                {
                  name: 'RateLimitRetryBackoffMaxMS',
                  label: t('Maximum delay (ms)'),
                  max: 600000,
                },
                {
                  name: 'RateLimitRetryBackoffJitterPct',
                  label: t('Jitter (%)'),
                  max: 100,
                },
              ] as const
            ).map((item) => (
              <FormField
                key={item.name}
                control={form.control}
                name={item.name}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{item.label}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={0}
                        max={item.max}
                        step={1}
                        {...safeNumberFieldProps(field)}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            ))}
          </div>
        </div>
      </SettingsCard>
    </>
  )
}
