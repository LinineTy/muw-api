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

import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'

import { SettingsSwitchField } from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import { useSystemOptions } from '../hooks/use-system-options'
import { useUpdateOption } from '../hooks/use-update-option'

// resolveApiDomainsDraft 把 ApiDomains 选项还原成每行一个域名的文本。
// 新键缺失或损坏时回落到旧单值字段，避免升级后输入框被清空。
function resolveApiDomainsDraft(
  options: ReadonlyArray<{ key: string; value?: string }>
): string {
  const raw = options.find((item) => item.key === 'ApiDomains')?.value
  if (raw) {
    try {
      const parsed: unknown = JSON.parse(raw)
      if (Array.isArray(parsed)) {
        return parsed
          .filter((item): item is string => typeof item === 'string')
          .join('\n')
      }
    } catch {
      // 落到旧字段
    }
  }
  return options.find((item) => item.key === 'ApiDomain')?.value ?? ''
}

interface DomainStats {
  assigned: number
  total: number
  domains: string[]
  enforced: boolean
}

interface DomainCheck {
  domain: string
  ok: boolean
  status: number
  latency_ms: number
  error?: string
}

export function ApiInfoSection() {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const [apiDomainDraft, setApiDomainDraft] = useState<string | null>(null)
  const [apiDomainEnforceDraft, setApiDomainEnforceDraft] = useState<
    boolean | null
  >(null)

  const systemOptions = useSystemOptions()
  // 选项接口在异常或被 mock 时不一定给数组：先兜一层，别让 .find 把整节炸掉。
  const apiDomainOptions = Array.isArray(systemOptions.data?.data)
    ? systemOptions.data.data
    : []
  const apiDomainsValue = resolveApiDomainsDraft(apiDomainOptions)
  const apiDomainEnforceValue =
    (apiDomainOptions.find((item) => item.key === 'ApiDomainEnforce')?.value ??
      '') === 'true'

  const [domainStats, setDomainStats] = useState<DomainStats | null>(null)
  const [checkingDomains, setCheckingDomains] = useState(false)
  const [domainChecks, setDomainChecks] = useState<DomainCheck[]>([])

  const loadDomainStats = useCallback(async () => {
    try {
      const res = await api.get('/api/option/api_domain_stats')
      const payload = (res.data as { data?: DomainStats }).data ?? null
      setDomainStats(payload)
    } catch {
      setDomainStats(null)
    }
  }, [])

  useEffect(() => {
    void loadDomainStats()
  }, [loadDomainStats])

  const handleCheckDomains = async () => {
    setCheckingDomains(true)
    try {
      const res = await api.post('/api/option/api_domain_check')
      const payload = (res.data as { data?: DomainCheck[] }).data ?? []
      setDomainChecks(payload)
    } catch (error) {
      handleServerError(error, t('Failed to check domain connectivity'))
    } finally {
      setCheckingDomains(false)
    }
  }

  const handleSaveApiDomain = async () => {
    try {
      const domains = (apiDomainDraft ?? apiDomainsValue)
        .split('\n')
        .map((item) => item.trim())
        .filter(Boolean)
      const enforce = apiDomainEnforceDraft ?? apiDomainEnforceValue
      await updateOption.mutateAsync({
        key: 'ApiDomains',
        value: JSON.stringify(domains),
      })
      // 旧单值字段同步成主域：读取旧字段的代码与升级回退逻辑都不会复活旧域名。
      await updateOption.mutateAsync({
        key: 'ApiDomain',
        value: domains[0] ?? '',
      })
      await updateOption.mutateAsync({
        key: 'ApiDomainEnforce',
        value: enforce,
      })
      setApiDomainDraft(null)
      setApiDomainEnforceDraft(null)
      setDomainChecks([])
      void loadDomainStats()
      toast.success(t('Setting saved'))
    } catch (error) {
      handleServerError(error, t('Failed to update setting'))
    }
  }

  return (
    <SettingsSection title={t('API Addresses')}>
      <div className='space-y-3 rounded-lg border p-3'>
        <div className='space-y-1'>
          <span className='text-sm font-medium'>
            {t('Dedicated API domain')}
          </span>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Leave empty to disable. Each account gets <label>.<domain>; requests there must use that account key.'
            )}
          </p>
        </div>
        <Textarea
          value={apiDomainDraft ?? apiDomainsValue}
          onChange={(e) => setApiDomainDraft(e.target.value)}
          placeholder='api.example.com'
          rows={3}
          className='max-w-md font-mono'
        />
        <p className='text-muted-foreground text-xs'>
          {t(
            'One domain per line. The first domain is the primary one shown in the console.'
          )}
        </p>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Once set, only these domains serve model interfaces; the panel domain stops serving them.'
          )}
        </p>
        <SettingsSwitchField
          checked={apiDomainEnforceDraft ?? apiDomainEnforceValue}
          onCheckedChange={(checked) => setApiDomainEnforceDraft(checked)}
          label={t(
            'Reject requests on the shared domain when dedicated domains are enabled'
          )}
          description={t(
            'Off by default: any account key still works on the shared domain itself.'
          )}
        />
        {/* 正常情况每个账号注册时就有前缀，这个数字恒等于账号总数，没有信息量；
            只在真的缺前缀时才提示（管理员清空过、或存量回填失败）。 */}
        {domainStats && domainStats.assigned < domainStats.total && (
          <p className='text-warning text-xs'>
            {t('{{missing}} of {{total}} accounts have no API prefix yet', {
              missing: domainStats.total - domainStats.assigned,
              total: domainStats.total,
            })}
          </p>
        )}
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            size='sm'
            variant='secondary'
            onClick={handleSaveApiDomain}
            disabled={updateOption.isPending}
          >
            {updateOption.isPending ? t('Saving...') : t('Save')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={handleCheckDomains}
            disabled={checkingDomains}
          >
            {checkingDomains ? t('Checking...') : t('Check connectivity')}
          </Button>
        </div>
        {domainChecks.length > 0 && (
          <ul className='space-y-1'>
            {domainChecks.map((item) => (
              <li
                key={item.domain}
                className='flex flex-wrap items-center gap-2 text-xs'
              >
                <span
                  className={item.ok ? 'text-emerald-600' : 'text-destructive'}
                >
                  {item.ok ? 'OK' : 'FAIL'}
                </span>
                <span className='font-mono'>{item.domain}</span>
                <span className='text-muted-foreground'>
                  {item.ok
                    ? t('HTTP {{status}} in {{ms}} ms', {
                        status: item.status,
                        ms: item.latency_ms,
                      })
                    : (item.error ?? t('Request failed'))}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </SettingsSection>
  )
}
