// @muw-owned
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { RELAY_ENDPOINTS, type RelayEndpointId } from '@/lib/endpoints'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'

type EndpointFormValues = Record<RelayEndpointId, boolean>

/**
 * 对外接口开关：按协议族关闭站点对外的 relay 端点。
 *
 * 关掉的端点在后端 TokenAuth 之前就回 403（code=ENDPOINT_DISABLED），不写使用日志、
 * 不扣费、不进健康度；这里只负责把这组布尔值写进 `endpoint_setting.*`。
 */
export function EndpointSettingsSection({
  defaultValues,
}: {
  defaultValues: EndpointFormValues
}) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<EndpointFormValues>({ defaultValues })
  useResetForm(form, defaultValues)

  const onSubmit = async (data: EndpointFormValues) => {
    // 只提交改过的项：每个开关是独立键，未改的不必重写、也不会触发各自的副作用
    const changed = RELAY_ENDPOINTS.filter(
      (endpoint) => data[endpoint.id] !== defaultValues[endpoint.id]
    )
    for (const endpoint of changed) {
      await updateOption.mutateAsync({
        key: `endpoint_setting.${endpoint.id}`,
        value: data[endpoint.id],
      })
    }
  }

  return (
    <SettingsSection title={t('Relay Endpoints')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <p className='text-muted-foreground text-sm'>
            {t(
              'A disabled endpoint answers 403 before authentication, routing or billing, so no usage log or quota is written. Connected clients stop immediately.'
            )}
          </p>
          {RELAY_ENDPOINTS.map((endpoint) => (
            <FormField
              key={endpoint.id}
              control={form.control}
              name={endpoint.id}
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t(endpoint.label)}</FormLabel>
                    <FormDescription className='space-y-1'>
                      <span className='block'>{t(endpoint.description)}</span>
                      <span className='block space-y-0.5'>
                        {endpoint.paths.map((path) => (
                          <code
                            key={path}
                            className='text-muted-foreground block text-[11px] break-words'
                          >
                            {path}
                          </code>
                        ))}
                      </span>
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
          ))}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
