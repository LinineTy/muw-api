// @muw-owned
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import { useSystemOptions } from '../hooks/use-system-options'
import { useUpdateOptionsBulk } from '../hooks/use-update-option'

// 支付宝直连的选项键；后端注册名是 alipay_setting，键名取 json 标签。
const OPTION_KEYS = {
  enabled: 'alipay_setting.enabled',
  sandbox: 'alipay_setting.sandbox',
  appId: 'alipay_setting.app_id',
  privateKey: 'alipay_setting.private_key',
  alipayPublicKey: 'alipay_setting.alipay_public_key',
  appCertPublicKey: 'alipay_setting.app_cert_public_key',
  alipayCertPublicKey: 'alipay_setting.alipay_cert_public_key',
  alipayRootCert: 'alipay_setting.alipay_root_cert',
  sellerId: 'alipay_setting.seller_id',
  subject: 'alipay_setting.subject',
  timeoutExpress: 'alipay_setting.timeout_express',
} as const

// 私钥不回传：设置接口只给「配没配」，页面留空即保持原值。
const ALIPAY_KEY_CONFIGURED_OPTION = 'AlipayKeyConfigured'

type DraftKey = keyof typeof OPTION_KEYS

interface AlipayDraft {
  enabled: boolean
  sandbox: boolean
  appId: string
  privateKey: string
  alipayPublicKey: string
  appCertPublicKey: string
  alipayCertPublicKey: string
  alipayRootCert: string
  sellerId: string
  subject: string
  timeoutExpress: string
}

function readOptions(
  options: Array<{ key: string; value: string }>
): AlipayDraft {
  const valueOf = (key: string) =>
    options.find((item) => item.key === key)?.value ?? ''

  return {
    enabled: valueOf(OPTION_KEYS.enabled) === 'true',
    sandbox: valueOf(OPTION_KEYS.sandbox) === 'true',
    appId: valueOf(OPTION_KEYS.appId),
    privateKey: valueOf(OPTION_KEYS.privateKey),
    alipayPublicKey: valueOf(OPTION_KEYS.alipayPublicKey),
    appCertPublicKey: valueOf(OPTION_KEYS.appCertPublicKey),
    alipayCertPublicKey: valueOf(OPTION_KEYS.alipayCertPublicKey),
    alipayRootCert: valueOf(OPTION_KEYS.alipayRootCert),
    sellerId: valueOf(OPTION_KEYS.sellerId),
    subject: valueOf(OPTION_KEYS.subject),
    timeoutExpress: valueOf(OPTION_KEYS.timeoutExpress) || '30m',
  }
}

export function AlipayDirectSettings() {
  const { t } = useTranslation()
  const updateOptions = useUpdateOptionsBulk()
  const systemOptions = useSystemOptions()
  const options = useMemo(
    () =>
      Array.isArray(systemOptions.data?.data) ? systemOptions.data.data : [],
    [systemOptions.data]
  )

  const privateKeyConfigured = useMemo(
    () =>
      options.some(
        (item) =>
          item.key === ALIPAY_KEY_CONFIGURED_OPTION && item.value === 'true'
      ),
    [options]
  )

  const initial = useMemo(() => readOptions(options), [options])
  const [draft, setDraft] = useState<AlipayDraft>(initial)

  // 选项重新拉取后（保存成功会失效缓存）用服务端值校准表单。
  useEffect(() => {
    setDraft(initial)
  }, [initial])

  const certMode = useMemo(
    () =>
      draft.appCertPublicKey.trim() !== '' &&
      draft.alipayCertPublicKey.trim() !== '' &&
      draft.alipayRootCert.trim() !== '',
    [draft]
  )

  const changes = useMemo(() => {
    const list: Array<{ key: string; value: string | boolean }> = []
    ;(Object.keys(OPTION_KEYS) as DraftKey[]).forEach((field) => {
      if (draft[field] !== initial[field]) {
        list.push({ key: OPTION_KEYS[field], value: draft[field] })
      }
    })
    return list
  }, [draft, initial])

  const handleSave = async () => {
    if (changes.length === 0) return
    try {
      // 一次请求整批落库：私钥/公钥/证书必须同时生效，逐条保存失败会留下半套配置。
      await updateOptions.mutateAsync({ options: changes })
    } catch {
      // hook 已提示失败原因；草稿保留在表单里，可以直接重试。
    }
  }

  const saving = updateOptions.isPending

  return (
    <div className='space-y-6'>
      <div>
        <h3 className='text-lg font-medium'>{t('Alipay direct payment')}</h3>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Connect the official Alipay gateway. Turn it on after the payment products are signed and the merchant keys are filled in.'
          )}
        </p>
      </div>

      <Alert>
        <AlertTitle>{t('Alipay key safety')}</AlertTitle>
        <AlertDescription>
          {t(
            'The private key is stored in the options table and never echoed to end users. Rotate it from the Alipay console if it leaks.'
          )}
        </AlertDescription>
      </Alert>

      <div className='grid gap-6 @lg/content:grid-cols-2'>
        <div className='flex items-center justify-between gap-4 rounded-lg border p-4'>
          <div className='min-w-0'>
            <Label htmlFor='alipay-enabled'>
              {t('Enable Alipay direct payment')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t('Only payment methods marked as Alipay use this setting')}
            </p>
          </div>
          <Switch
            id='alipay-enabled'
            checked={draft.enabled}
            onCheckedChange={(checked) =>
              setDraft((value) => ({ ...value, enabled: checked }))
            }
          />
        </div>

        <div className='flex items-center justify-between gap-4 rounded-lg border p-4'>
          <div className='min-w-0'>
            <Label htmlFor='alipay-sandbox'>{t('Sandbox mode')}</Label>
            <p className='text-muted-foreground text-xs'>
              {t('Use the Alipay sandbox gateway for testing')}
            </p>
          </div>
          <Switch
            id='alipay-sandbox'
            checked={draft.sandbox}
            onCheckedChange={(checked) =>
              setDraft((value) => ({ ...value, sandbox: checked }))
            }
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-app-id'>{t('Alipay App ID')}</Label>
          <Input
            id='alipay-app-id'
            value={draft.appId}
            onChange={(event) =>
              setDraft((value) => ({ ...value, appId: event.target.value }))
            }
            placeholder='2021000000000000'
            autoComplete='off'
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-seller-id'>
            {t('Alipay seller ID (PID)')}
          </Label>
          <Input
            id='alipay-seller-id'
            value={draft.sellerId}
            onChange={(event) =>
              setDraft((value) => ({ ...value, sellerId: event.target.value }))
            }
            placeholder='2088000000000000'
            autoComplete='off'
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-subject'>{t('Order subject')}</Label>
          <Input
            id='alipay-subject'
            value={draft.subject}
            onChange={(event) =>
              setDraft((value) => ({ ...value, subject: event.target.value }))
            }
            placeholder={t('Leave blank to use the site name')}
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-timeout'>{t('Payment timeout')}</Label>
          <Input
            id='alipay-timeout'
            value={draft.timeoutExpress}
            onChange={(event) =>
              setDraft((value) => ({
                ...value,
                timeoutExpress: event.target.value,
              }))
            }
            placeholder='30m'
          />
        </div>
      </div>

      <div className='space-y-2'>
        <Label htmlFor='alipay-private-key'>{t('App private key')}</Label>
        <Textarea
          id='alipay-private-key'
          value={draft.privateKey}
          onChange={(event) =>
            setDraft((value) => ({ ...value, privateKey: event.target.value }))
          }
          rows={4}
          className='font-mono text-xs'
          placeholder={t('Paste the PEM private key or the raw base64 content')}
        />
        {privateKeyConfigured && (
          <p className='text-muted-foreground text-xs'>
            {t(
              'A private key is already saved. Leave this blank to keep it, or paste a new key to replace it.'
            )}
          </p>
        )}
      </div>

      <div className='space-y-2'>
        <Label htmlFor='alipay-public-key'>
          {t('Alipay public key (public key mode)')}
        </Label>
        <Textarea
          id='alipay-public-key'
          value={draft.alipayPublicKey}
          onChange={(event) =>
            setDraft((value) => ({
              ...value,
              alipayPublicKey: event.target.value,
            }))
          }
          rows={4}
          className='font-mono text-xs'
          placeholder={t('Paste the Alipay public key')}
        />
        <p className='text-muted-foreground text-xs'>
          {certMode
            ? t(
                'All three certificates are filled in, so certificate mode is used and the public key above is ignored.'
              )
            : t(
                'Fill in the three certificates below to switch to certificate mode.'
              )}
        </p>
      </div>

      <div className='grid gap-4'>
        <div className='space-y-2'>
          <Label htmlFor='alipay-app-cert'>
            {t('App public key certificate')}
          </Label>
          <Textarea
            id='alipay-app-cert'
            value={draft.appCertPublicKey}
            onChange={(event) =>
              setDraft((value) => ({
                ...value,
                appCertPublicKey: event.target.value,
              }))
            }
            rows={3}
            className='font-mono text-xs'
            placeholder='appCertPublicKey_2021000000000000.crt'
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-public-cert'>
            {t('Alipay public key certificate')}
          </Label>
          <Textarea
            id='alipay-public-cert'
            value={draft.alipayCertPublicKey}
            onChange={(event) =>
              setDraft((value) => ({
                ...value,
                alipayCertPublicKey: event.target.value,
              }))
            }
            rows={3}
            className='font-mono text-xs'
            placeholder='alipayCertPublicKey_RSA2.crt'
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='alipay-root-cert'>
            {t('Alipay root certificate')}
          </Label>
          <Textarea
            id='alipay-root-cert'
            value={draft.alipayRootCert}
            onChange={(event) =>
              setDraft((value) => ({
                ...value,
                alipayRootCert: event.target.value,
              }))
            }
            rows={3}
            className='font-mono text-xs'
            placeholder='alipayRootCert.crt'
          />
        </div>
      </div>

      <div className='flex justify-end'>
        <Button
          type='button'
          onClick={handleSave}
          disabled={saving || changes.length === 0}
        >
          {saving ? t('Saving...') : t('Save Alipay settings')}
        </Button>
      </div>
    </div>
  )
}
