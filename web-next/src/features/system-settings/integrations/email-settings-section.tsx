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
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormMessage,
} from '@/components/ui/form'
import { handleServerError } from '@/lib/handle-server-error'

import { SettingsForm } from '../components/settings-form-layout'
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
    }),
    [defaultValues]
  )

  const form = useForm<EmailFormValues>({
    resolver: zodResolver(emailSchema),
    defaultValues: initialValues,
  })

  const isSaving = form.formState.isSubmitting || updateOption.isPending
  useResetForm(form, isSaving ? undefined : initialValues)

  const onSubmit = async (values: EmailFormValues) => {
    const providers = serializeEmailProviders(values.EmailProviders)
    try {
      await updateOption.mutateAsync({
        key: 'EmailProviders',
        value: providers,
      })
      // 清掉一次性输入的密钥（靠 xxx_configured 记住它还在），并把这批值当作新基线：
      // 保存按钮随之回到「没有改动」的禁用态
      form.reset({
        EmailProviders: values.EmailProviders.map((entry) => ({
          ...entry,
          apiKey: '',
          token: '',
          apiKeyConfigured: entry.apiKeyConfigured || entry.apiKey !== '',
          tokenConfigured: entry.tokenConfigured || entry.token !== '',
        })),
      })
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
            // 这个页面的改动全靠它落库，没改动时不该亮着
            isSaveDisabled={!form.formState.isDirty}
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
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
