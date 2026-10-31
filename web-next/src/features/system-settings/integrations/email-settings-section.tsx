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
import { useMemo } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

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
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { parseQuotaFromDollars, quotaUnitsToDollars } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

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
import { EmailProviderList } from './email-provider-list'
import {
  createEmailSchema,
  parseEmailProviderDefaults,
  serializeEmailProviders,
  type EmailFormValues,
  type EmailSettingsDefaults,
} from './email-settings-schema'

type EmailSettingsSectionProps = {
  defaultValues: EmailSettingsDefaults
}

type SmtpSecurityMode = 'none' | 'ssl_tls' | 'starttls'

function getSmtpSecurityMode(values: {
  SMTPSSLEnabled: boolean
  SMTPStartTLSEnabled: boolean
}): SmtpSecurityMode {
  if (values.SMTPSSLEnabled) return 'ssl_tls'
  if (values.SMTPStartTLSEnabled) return 'starttls'
  return 'none'
}

export function EmailSettingsSection({
  defaultValues,
}: EmailSettingsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const emailSchema = createEmailSchema(t)
  const initialValues = useMemo(
    () => ({
      ...defaultValues,
      EmailProviders: parseEmailProviderDefaults(defaultValues.EmailProviders),
      QuotaRemindThreshold: String(
        quotaUnitsToDollars(Number(defaultValues.QuotaRemindThreshold) || 0)
      ),
    }),
    [defaultValues]
  )

  const form = useForm<EmailFormValues>({
    resolver: zodResolver(emailSchema),
    defaultValues: initialValues,
  })

  const [smtpServer, smtpAccount, smtpSSL, smtpStartTLS, quotaRemindEnabled] =
    useWatch({
      control: form.control,
      name: [
        'SMTPServer',
        'SMTPAccount',
        'SMTPSSLEnabled',
        'SMTPStartTLSEnabled',
        'QuotaRemindEnabled',
      ],
    })
  const smtpConfigured = smtpServer.trim() !== '' || smtpAccount.trim() !== ''
  const tokensOnly = getCurrencyDisplay().meta.kind === 'tokens'
  const isSaving = form.formState.isSubmitting || updateOption.isPending
  useResetForm(form, isSaving ? undefined : initialValues)

  const onSubmit = async (values: EmailFormValues) => {
    const securityMode = getSmtpSecurityMode(values)
    const sanitized = {
      SMTPServer: values.SMTPServer.trim(),
      SMTPPort: values.SMTPPort.trim(),
      SMTPAccount: values.SMTPAccount.trim(),
      SMTPFrom: values.SMTPFrom.trim(),
      SMTPToken: values.SMTPToken.trim(),
      SMTPSSLEnabled: securityMode === 'ssl_tls',
      SMTPStartTLSEnabled: securityMode === 'starttls',
      SMTPInsecureSkipVerify: values.SMTPInsecureSkipVerify,
      SMTPForceAuthLogin: values.SMTPForceAuthLogin,
    }

    const initial = {
      SMTPServer: defaultValues.SMTPServer.trim(),
      SMTPPort: defaultValues.SMTPPort.trim(),
      SMTPAccount: defaultValues.SMTPAccount.trim(),
      SMTPFrom: defaultValues.SMTPFrom.trim(),
      SMTPToken: defaultValues.SMTPToken.trim(),
      SMTPSSLEnabled: defaultValues.SMTPSSLEnabled,
      SMTPStartTLSEnabled: defaultValues.SMTPStartTLSEnabled,
      SMTPInsecureSkipVerify: defaultValues.SMTPInsecureSkipVerify,
      SMTPForceAuthLogin: defaultValues.SMTPForceAuthLogin,
    }

    const updates: Array<{ key: string; value: string | boolean }> = []

    // 凭据先落库、通道选择后写：配置写失败时不要把「在用」指向一条发不出的通道
    if (sanitized.SMTPServer !== initial.SMTPServer) {
      updates.push({ key: 'SMTPServer', value: sanitized.SMTPServer })
    }
    if (sanitized.SMTPPort !== initial.SMTPPort) {
      updates.push({ key: 'SMTPPort', value: sanitized.SMTPPort })
    }
    if (sanitized.SMTPAccount !== initial.SMTPAccount) {
      updates.push({ key: 'SMTPAccount', value: sanitized.SMTPAccount })
    }
    if (sanitized.SMTPFrom !== initial.SMTPFrom) {
      updates.push({ key: 'SMTPFrom', value: sanitized.SMTPFrom })
    }
    if (sanitized.SMTPToken && sanitized.SMTPToken !== initial.SMTPToken) {
      updates.push({ key: 'SMTPToken', value: sanitized.SMTPToken })
    }
    if (sanitized.SMTPSSLEnabled !== initial.SMTPSSLEnabled) {
      updates.push({ key: 'SMTPSSLEnabled', value: sanitized.SMTPSSLEnabled })
    }
    if (sanitized.SMTPStartTLSEnabled !== initial.SMTPStartTLSEnabled) {
      updates.push({
        key: 'SMTPStartTLSEnabled',
        value: sanitized.SMTPStartTLSEnabled,
      })
    }
    if (sanitized.SMTPInsecureSkipVerify !== initial.SMTPInsecureSkipVerify) {
      updates.push({
        key: 'SMTPInsecureSkipVerify',
        value: sanitized.SMTPInsecureSkipVerify,
      })
    }
    if (sanitized.SMTPForceAuthLogin !== initial.SMTPForceAuthLogin) {
      updates.push({
        key: 'SMTPForceAuthLogin',
        value: sanitized.SMTPForceAuthLogin,
      })
    }

    // 通道清单：密钥留空表示沿用它，序列化时不带 api_key 字段
    const providers = serializeEmailProviders(values.EmailProviders)
    if (providers !== serializeEmailProviders(initialValues.EmailProviders)) {
      updates.push({ key: 'EmailProviders', value: providers })
    }

    if (values.QuotaRemindEnabled !== defaultValues.QuotaRemindEnabled) {
      updates.push({
        key: 'QuotaRemindEnabled',
        value: values.QuotaRemindEnabled,
      })
    }

    const threshold = values.QuotaRemindThreshold.trim()
    if (threshold !== initialValues.QuotaRemindThreshold) {
      updates.push({
        key: 'QuotaRemindThreshold',
        value: String(parseQuotaFromDollars(Number(threshold || 0))),
      })
    }

    try {
      for (const update of updates) {
        await updateOption.mutateAsync(update)
      }
      form.setValue('SMTPToken', '')
      form.setValue(
        'EmailProviders',
        values.EmailProviders.map((entry) => ({ ...entry, apiKey: '' }))
      )
    } catch (error) {
      handleServerError(error)
    }
  }

  return (
    <SettingsSection title={t('Email & Notifications')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={isSaving}
          />
          <FormField
            control={form.control}
            name='EmailProviders'
            render={({ field }) => (
              <FormItem data-settings-form-span='full'>
                <FormControl>
                  <EmailProviderList
                    value={field.value}
                    onChange={field.onChange}
                    disabled={isSaving}
                    smtpConfigured={smtpConfigured}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <>
            <FormField
              control={form.control}
              name='SMTPServer'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('SMTP Host')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      placeholder={t('smtp.example.com')}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Hostname or IP of your SMTP provider')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <div className='grid gap-6 @lg/content:grid-cols-2'>
              <FormField
                control={form.control}
                name='SMTPPort'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Port')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='off'
                        type='number'
                        placeholder='587'
                        {...field}
                        onChange={(event) => field.onChange(event.target.value)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Common ports include 25, 465, and 587')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormItem>
                <FormLabel>{t('SMTP encryption')}</FormLabel>
                <FormControl>
                  <RadioGroup
                    value={getSmtpSecurityMode({
                      SMTPSSLEnabled: smtpSSL,
                      SMTPStartTLSEnabled: smtpStartTLS,
                    })}
                    onValueChange={(value) => {
                      const mode = value as SmtpSecurityMode
                      form.setValue('SMTPSSLEnabled', mode === 'ssl_tls', {
                        shouldDirty: true,
                      })
                      form.setValue(
                        'SMTPStartTLSEnabled',
                        mode === 'starttls',
                        {
                          shouldDirty: true,
                        }
                      )
                    }}
                    className='gap-3'
                  >
                    <div className='flex items-center gap-2'>
                      <RadioGroupItem value='none' id='smtp-security-none' />
                      <Label
                        htmlFor='smtp-security-none'
                        className='cursor-pointer font-normal'
                      >
                        {t('No encryption')}
                      </Label>
                    </div>
                    <div className='flex items-center gap-2'>
                      <RadioGroupItem
                        value='ssl_tls'
                        id='smtp-security-ssl-tls'
                      />
                      <Label
                        htmlFor='smtp-security-ssl-tls'
                        className='cursor-pointer font-normal'
                      >
                        {t('SSL/TLS')}
                      </Label>
                    </div>
                    <div className='flex items-center gap-2'>
                      <RadioGroupItem
                        value='starttls'
                        id='smtp-security-starttls'
                      />
                      <Label
                        htmlFor='smtp-security-starttls'
                        className='cursor-pointer font-normal'
                      >
                        {t('STARTTLS')}
                      </Label>
                    </div>
                  </RadioGroup>
                </FormControl>
                <FormDescription>
                  {t('Choose one SMTP transport security mode')}
                </FormDescription>
              </FormItem>

              <FormField
                control={form.control}
                name='SMTPInsecureSkipVerify'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>
                        {t('Skip SMTP TLS certificate verification')}
                      </FormLabel>
                      <FormDescription>
                        {t(
                          'Allow self-signed or hostname-mismatched SMTP certificates'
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

              <FormField
                control={form.control}
                name='SMTPForceAuthLogin'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Force AUTH LOGIN')}</FormLabel>
                      <FormDescription>
                        {t('Force SMTP authentication using AUTH LOGIN method')}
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
            </div>

            <FormField
              control={form.control}
              name='SMTPAccount'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Username')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      placeholder={t('noreply@example.com')}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Account used when authenticating with the SMTP server')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='SMTPFrom'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('From Address')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      placeholder={t('New API &lt;noreply@example.com&gt;')}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Display name and email used in outgoing messages')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='SMTPToken'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Password / Access Token')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      type='password'
                      placeholder={t('Enter new token to update')}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Leave blank to keep the existing credential')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </>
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
                          autoComplete='off'
                          type='number'
                          min={0}
                          step={tokensOnly ? 1 : 0.000001}
                          {...field}
                          onChange={(event) =>
                            field.onChange(event.target.value)
                          }
                        />
                      </FormControl>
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
