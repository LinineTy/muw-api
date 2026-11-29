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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ExternalLink } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  CHANNEL_TYPE_BASE_URL_TIPS,
  CHANNEL_TYPE_OPENCODE_ZEN,
  CHANNEL_TYPE_OPTIONS,
  CODING_PLAN_PROVIDER_DISABLED,
  CODING_PLAN_PROVIDER_OPTIONS,
} from '@/features/channels/constants'
import { getKeyPromptForType } from '@/features/channels/lib/channel-utils'
import { createProxy, listProxies } from '@/features/proxies/api'

import {
  createAccount,
  deleteAccount,
  getAccount,
  getAccountChannelRefs,
  updateAccount,
} from '../api'
import {
  readAccountKeyless,
  readAccountProbeInterval,
  readAccountProxy,
  readAccountProxyId,
  writeAccountKeyless,
  writeAccountProbeInterval,
  writeAccountProxy,
  writeAccountProxyId,
} from '../setting'
import { AccountMultiKeyManager } from './account-multi-key-manager'
import { CodingPlanProviderLabel } from './coding-plan-provider-label'
import {
  OpenDesignAuthorizeDialog,
  formatSessionExpiry,
} from './opendesign-authorize-dialog'

const DEFAULT_DISABLE_THRESHOLD = 95
const DEFAULT_ENABLE_THRESHOLD = 80

export function AccountMutateDrawer({
  open,
  onOpenChange,
  accountId,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  accountId: number | null
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const isEdit = accountId !== null

  const [name, setName] = useState('')
  const [type, setType] = useState(1)
  const [key, setKey] = useState('')
  const [keyTouched, setKeyTouched] = useState(false)
  const [keyless, setKeyless] = useState(false)
  const [baseURL, setBaseURL] = useState('')
  const [remark, setRemark] = useState('')
  const [accountSetting, setAccountSetting] = useState('')
  const [proxy, setProxy] = useState('')
  const [proxyId, setProxyId] = useState(0)
  // 代理模式：none=不使用 / select=选一条已建好的 / manual=手填（保存时新建一条）
  const [proxyMode, setProxyMode] = useState<'none' | 'select' | 'manual'>(
    'none'
  )
  const proxyQuery = useQuery({ queryKey: ['proxies'], queryFn: listProxies })
  const proxyOptions = (proxyQuery.data ?? []).filter((item) => item.enabled)
  const [probeInterval, setProbeInterval] = useState('')
  const [isMultiKey, setIsMultiKey] = useState(false)
  const [multiKeyMode, setMultiKeyMode] = useState('polling')
  const [status, setStatus] = useState(1)
  // 编码套餐监控（凭证自带状态，随账户走）
  const [planEnabled, setPlanEnabled] = useState(false)
  const [planProvider, setPlanProvider] = useState('zhipu')
  const [planKey, setPlanKey] = useState('')
  const [authorizeOpen, setAuthorizeOpen] = useState(false)
  const [authorizedInfo, setAuthorizedInfo] = useState<{
    account?: string
    expiresAt?: string
  } | null>(null)
  const [planKeyTouched, setPlanKeyTouched] = useState(false)
  const [planAutoControl, setPlanAutoControl] = useState(false)
  const [ruleEnabled, setRuleEnabled] = useState(false)
  const [ruleStatusCodes, setRuleStatusCodes] = useState('')
  const [ruleKeywords, setRuleKeywords] = useState('')
  // 连续命中次数阈值：1 = 首次命中即停（3＝连续命中三次、期间无成功才停）
  const [ruleThreshold, setRuleThreshold] = useState('1')
  const [planDisableThreshold, setPlanDisableThreshold] = useState(
    DEFAULT_DISABLE_THRESHOLD
  )
  const [planEnableThreshold, setPlanEnableThreshold] = useState(
    DEFAULT_ENABLE_THRESHOLD
  )
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open || accountId === null) return
    let cancelled = false
    setLoading(true)
    void (async () => {
      try {
        const account = await getAccount(accountId)
        if (cancelled) return
        setName(account.name)
        setType(account.type)
        setBaseURL(account.base_url ?? '')
        setRemark(account.remark ?? '')
        setAccountSetting(account.setting ?? '')
        setKeyless(readAccountKeyless(account.setting))
        const boundProxyId = readAccountProxyId(account.setting)
        const rawProxy = readAccountProxy(account.setting)
        setProxyId(boundProxyId)
        setProxy(rawProxy)
        setProxyMode(boundProxyId > 0 ? 'select' : rawProxy ? 'manual' : 'none')
        setProbeInterval(readAccountProbeInterval(account.setting))
        setIsMultiKey(
          readAccountKeyless(account.setting)
            ? false
            : Boolean(account.channel_info?.is_multi_key)
        )
        setMultiKeyMode(account.channel_info?.multi_key_mode ?? 'polling')
        setStatus(account.status)
        const provider = account.coding_plan_provider ?? ''
        setPlanEnabled(
          !readAccountKeyless(account.setting) &&
            provider !== '' &&
            provider !== CODING_PLAN_PROVIDER_DISABLED
        )
        if (provider && provider !== CODING_PLAN_PROVIDER_DISABLED) {
          setPlanProvider(provider)
        }
        setPlanAutoControl(Boolean(account.coding_plan_auto_control))
        setPlanDisableThreshold(
          account.coding_plan_disable_threshold ?? DEFAULT_DISABLE_THRESHOLD
        )
        setPlanEnableThreshold(
          account.coding_plan_enable_threshold ?? DEFAULT_ENABLE_THRESHOLD
        )
        const planOn =
          (account.coding_plan_provider ?? '') !== '' &&
          account.coding_plan_provider !== CODING_PLAN_PROVIDER_DISABLED
        setRuleEnabled(
          !planOn && Boolean((account.disable_status_codes ?? '').trim())
        )
        setRuleStatusCodes(account.disable_status_codes ?? '')
        setRuleKeywords(account.disable_keywords ?? '')
        setRuleThreshold(String(account.disable_rule_threshold ?? 1))
        setPlanKey('')
        setPlanKeyTouched(false)
      } catch {
        // 加载失败保持空表单；保存会整体覆盖，此处不阻断
      } finally {
        if (!cancelled) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [open, accountId])

  // 引用渠道（反查）：账户被哪些渠道用着，删除前能一眼看到
  const { data: refs } = useQuery({
    queryKey: ['account-channel-refs', accountId],
    queryFn: () => getAccountChannelRefs(accountId as number),
    enabled: open && accountId !== null,
  })

  // 空密钥对「允许空密钥」的类型（OpenCode Zen 免费档）是合法凭证，账户侧不该拦：
  // 后端 validateAccount 同样放行，判据同 constant.ChannelTypeAllowsEmptyKey。
  const emptyKeyAllowed = keyless || type === CHANNEL_TYPE_OPENCODE_ZEN

  // 解析本次保存要落库的代理引用：手填就先建好（同址复用后端会返回既有 id），
  // 再把 proxy_id 写进 setting；老 proxy 字符串在走实体引用后清掉，避免两份真相。
  const resolveProxySetting = async (
    baseSetting: string | null | undefined
  ) => {
    if (proxyMode === 'manual' && proxy.trim() !== '') {
      const created = await createProxy({ url: proxy.trim() })
      const id = created?.id ?? 0
      if (id > 0) {
        setProxyId(id)
        return writeAccountProxy(writeAccountProxyId(baseSetting, id), '')
      }
    }
    if (proxyMode === 'select' && proxyId > 0) {
      return writeAccountProxy(writeAccountProxyId(baseSetting, proxyId), '')
    }
    return writeAccountProxy(writeAccountProxyId(baseSetting, 0), '')
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      const provider = planEnabled
        ? planProvider
        : CODING_PLAN_PROVIDER_DISABLED
      if (isEdit) {
        const payload: Parameters<typeof updateAccount>[0] = {
          id: accountId,
          name,
          base_url: baseURL,
          remark,
          setting: writeAccountKeyless(
            writeAccountProbeInterval(
              await resolveProxySetting(accountSetting),
              probeInterval
            ),
            keyless
          ),
          status,
          multi_key_mode: isMultiKey ? multiKeyMode : undefined,
          coding_plan_provider: provider,
          coding_plan_auto_control: planEnabled ? planAutoControl : false,
          coding_plan_disable_threshold: planEnabled
            ? planDisableThreshold
            : undefined,
          coding_plan_enable_threshold: planEnabled
            ? planEnableThreshold
            : undefined,
          disable_status_codes: ruleEnabled ? ruleStatusCodes.trim() : '',
          disable_keywords: ruleEnabled ? ruleKeywords.trim() : '',
          disable_rule_threshold: ruleEnabled
            ? Math.max(1, Number(ruleThreshold) || 1)
            : undefined,
        }
        // 允许空密钥的类型：把「清空」也发出去，否则切不回免费档。
        if (keyTouched && (key !== '' || emptyKeyAllowed)) {
          payload.key = key
        }
        if (planKeyTouched) {
          payload.coding_plan_key = planKey.trim()
        }
        await updateAccount(payload)
      } else {
        await createAccount({
          name,
          type,
          key,
          base_url: baseURL,
          remark,
          setting: writeAccountKeyless(
            writeAccountProbeInterval(
              await resolveProxySetting(null),
              probeInterval
            ),
            keyless
          ),
          is_multi_key: isMultiKey,
          multi_key_mode: multiKeyMode,
          coding_plan_provider: provider,
          coding_plan_key: planEnabled ? planKey.trim() : undefined,
          coding_plan_auto_control: planEnabled ? planAutoControl : false,
          coding_plan_disable_threshold: planEnabled
            ? planDisableThreshold
            : undefined,
          coding_plan_enable_threshold: planEnabled
            ? planEnableThreshold
            : undefined,
          disable_status_codes: ruleEnabled ? ruleStatusCodes.trim() : '',
          disable_keywords: ruleEnabled ? ruleKeywords.trim() : '',
          disable_rule_threshold: ruleEnabled
            ? Math.max(1, Number(ruleThreshold) || 1)
            : undefined,
        })
      }
    },
    onSuccess: () => {
      toast.success(isEdit ? t('Account updated') : t('Account created'))
      onSaved()
    },
    onError: (error) => {
      toast.error(error instanceof Error ? error.message : t('Save failed'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => deleteAccount(id),
    onSuccess: () => {
      toast.success(t('Account deleted'))
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
      onOpenChange(false)
    },
    onError: (error) => {
      toast.error(error instanceof Error ? error.message : t('Delete failed'))
    },
  })
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)

  const keyCount = key
    .split('\n')
    .map((k) => k.trim())
    .filter(Boolean).length

  // 上游地址提示（按账户类型）：阿里百炼专属域名这类「没有通用默认值」的厂商靠它引导填写。
  const baseUrlTip = CHANNEL_TYPE_BASE_URL_TIPS[type]

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className='flex w-[calc(100%-1.5rem)] flex-col gap-4 sm:max-w-lg'>
        <SheetHeader>
          <SheetTitle>
            {isEdit ? t('Edit Account') : t('Add Account')}
          </SheetTitle>
          <SheetDescription>
            {t(
              'Accounts hold credentials shared by channels; edit keys here instead of in each channel.'
            )}
          </SheetDescription>
        </SheetHeader>
        {loading ? (
          <div className='space-y-3 px-4'>
            <Skeleton className='h-8 w-full' />
            <Skeleton className='h-8 w-full' />
            <Skeleton className='h-20 w-full' />
          </div>
        ) : (
          <div className='flex-1 space-y-4 overflow-y-auto px-4 pb-4'>
            <div className='space-y-1.5'>
              <Label>{t('Name')}</Label>
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Type')}</Label>
              <Select
                items={CHANNEL_TYPE_OPTIONS.map((option) => ({
                  value: String(option.value),
                  label: option.label,
                }))}
                value={String(type)}
                onValueChange={(v) => setType(Number(v))}
                disabled={isEdit}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  {CHANNEL_TYPE_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={String(option.value)}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className='flex items-center justify-between rounded-lg border p-3'>
              <div className='space-y-0.5'>
                <p className='text-sm font-medium'>{t('Keyless access')}</p>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Send no Authorization or API key header. The upstream must allow anonymous access.'
                  )}
                </p>
              </div>
              <Switch
                aria-label={t('Keyless access')}
                checked={keyless}
                onCheckedChange={(v) => {
                  setKeyless(v)
                  if (v) {
                    setIsMultiKey(false)
                    setPlanEnabled(false)
                  }
                }}
              />
            </div>
            <div className={keyless ? 'hidden space-y-1.5' : 'space-y-1.5'}>
              <Label>{t('Key')}</Label>
              <Textarea
                value={key}
                onChange={(e) => {
                  setKey(e.target.value)
                  setKeyTouched(true)
                }}
                placeholder={
                  isEdit
                    ? t('Leave empty to keep current key')
                    : emptyKeyAllowed
                      ? t(getKeyPromptForType(type))
                      : t('One key per line for multi-key accounts')
                }
                rows={isMultiKey ? 5 : 2}
                className='font-mono text-xs'
              />
              {isMultiKey && keyCount > 0 && (
                <p className='text-muted-foreground text-xs'>
                  {t('{{count}} keys detected', { count: keyCount })}
                </p>
              )}
              {isEdit && (
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Saving this field replaces every existing key. Use multi-key management below to append or remove single keys.'
                  )}
                </p>
              )}
            </div>
            <div
              className={
                keyless
                  ? 'hidden items-center justify-between rounded-lg border p-3'
                  : 'flex items-center justify-between rounded-lg border p-3'
              }
            >
              <div className='space-y-0.5'>
                <p className='text-sm font-medium'>{t('Multi-key mode')}</p>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Poll or randomly pick among keys, status shared across channels'
                  )}
                </p>
              </div>
              <div className='flex items-center gap-2'>
                {isMultiKey && (
                  <Select
                    items={[
                      { value: 'polling', label: t('Polling') },
                      { value: 'random', label: t('Random') },
                    ]}
                    value={multiKeyMode}
                    onValueChange={(v) => v && setMultiKeyMode(v)}
                  >
                    <SelectTrigger className='h-8 w-28'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectItem value='polling'>{t('Polling')}</SelectItem>
                      <SelectItem value='random'>{t('Random')}</SelectItem>
                    </SelectContent>
                  </Select>
                )}
                <Switch
                  aria-label={t('Multi-key mode')}
                  checked={isMultiKey}
                  onCheckedChange={setIsMultiKey}
                />
              </div>
            </div>
            {!keyless && isEdit && accountId !== null && (
              <AccountMultiKeyManager
                accountId={accountId}
                onKeysChanged={(total) => setIsMultiKey(total > 1)}
              />
            )}
            <div className='space-y-1.5'>
              <Label>{t('Base URL')}</Label>
              <Input
                value={baseURL}
                onChange={(e) => setBaseURL(e.target.value)}
                placeholder={t('Optional, overrides the provider default')}
              />
              {baseUrlTip && (
                <p className='text-muted-foreground text-xs leading-relaxed'>
                  {t(baseUrlTip)}
                </p>
              )}
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Proxy')}</Label>
              <Select
                items={[
                  { value: 'none', label: t('Not using a proxy') },
                  ...proxyOptions.map((item) => ({
                    value: String(item.id),
                    label: item.name || item.host_port,
                  })),
                  { value: 'manual', label: t('Hand-fill a new proxy') },
                ]}
                value={proxyMode === 'select' ? String(proxyId) : proxyMode}
                onValueChange={(value) => {
                  const next = String(value)
                  if (next === 'manual') {
                    setProxyMode('manual')
                    return
                  }
                  if (next === 'none') {
                    setProxyMode('none')
                    setProxyId(0)
                    return
                  }
                  setProxyMode('select')
                  setProxyId(Number(next))
                }}
              >
                <SelectTrigger className='h-9'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    <SelectItem value='none'>
                      {t('Not using a proxy')}
                    </SelectItem>
                    {proxyOptions.map((item) => (
                      <SelectItem key={item.id} value={String(item.id)}>
                        {item.name || item.host_port}
                      </SelectItem>
                    ))}
                    <SelectItem value='manual'>
                      {t('Hand-fill a new proxy')}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
              {proxyMode === 'manual' && (
                <>
                  <Input
                    value={proxy}
                    onChange={(e) => setProxy(e.target.value)}
                    placeholder='socks5h://user:pass@127.0.0.1:1080'
                  />
                  <p className='text-muted-foreground text-xs leading-relaxed'>
                    {t('This will create a new proxy entry.')}
                  </p>
                </>
              )}
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {t(
                  'Used for this account’s requests; channels bound to this account follow it.'
                )}
              </p>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Recovery probe interval (minutes)')}</Label>
              <Input
                value={probeInterval}
                onChange={(e) => setProbeInterval(e.target.value)}
                inputMode='numeric'
                placeholder={t('Default (10)')}
              />
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {t(
                  'How often the automatic recovery probe retries this account while it is disabled by a rule. Empty = global default (10 minutes), max 7 days.'
                )}
              </p>
            </div>
            <div className='space-y-1.5'>
              <Label>{t('Remark')}</Label>
              <Input
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
              />
            </div>

            {/* 手动停用规则：两项都配且同时命中才停用**该账户**。规则挂账户而不是
                渠道——额度/凭证是账户属性，一个账户被多个渠道绑定时只配一处，命中也
                只停账户，选路自会跳过它。 */}
            <div className='space-y-3 rounded-lg border p-3'>
              <div className='flex items-center justify-between'>
                <div className='space-y-0.5'>
                  <p className='text-sm font-medium'>
                    {t('Manual disable rule')}
                  </p>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Status codes are required; error keywords are optional (one per line, all must match when set).'
                    )}
                  </p>
                </div>
                <Switch
                  aria-label={t('Manual disable rule')}
                  checked={ruleEnabled}
                  onCheckedChange={(v) => {
                    setRuleEnabled(v)
                    if (v) setPlanEnabled(false)
                  }}
                />
              </div>
              {ruleEnabled && (
                <div className='space-y-3'>
                  <div className='space-y-1.5'>
                    <Label className='text-xs'>
                      {t('Disable on status codes')}
                    </Label>
                    <Input
                      placeholder='429'
                      value={ruleStatusCodes}
                      onChange={(e) => setRuleStatusCodes(e.target.value)}
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label className='text-xs'>
                      {t('Disable on error keyword')}
                    </Label>
                    <Textarea
                      rows={2}
                      placeholder='insufficient balance'
                      value={ruleKeywords}
                      onChange={(e) => setRuleKeywords(e.target.value)}
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label className='text-xs'>
                      {t('Consecutive hits before disabling')}
                    </Label>
                    <Input
                      placeholder='1'
                      inputMode='numeric'
                      value={ruleThreshold}
                      onChange={(e) => setRuleThreshold(e.target.value)}
                    />
                    <p className='text-muted-foreground text-xs leading-relaxed'>
                      {t(
                        '1 = disable on the first match. Higher values count only consecutive matches within 10 minutes with no success in between.'
                      )}
                    </p>
                  </div>
                </div>
              )}
            </div>
            {/* 编码套餐监控：开关 + 厂商，查询地址固定走厂商官方，与 base_url 无关 */}
            <div className='space-y-3 rounded-lg border p-3'>
              <div className='flex items-center justify-between'>
                <div className='space-y-0.5'>
                  <p className='text-sm font-medium'>
                    {t('Coding plan quota monitoring')}
                  </p>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Query the plan quota of this account from the provider official endpoint.'
                    )}
                  </p>
                </div>
                <Switch
                  aria-label={t('Coding plan quota monitoring')}
                  disabled={keyless}
                  checked={planEnabled}
                  onCheckedChange={(v) => {
                    setPlanEnabled(v)
                    // 两套自动停用互斥：套餐按余量停、手动规则按错误停，都改同一个
                    // 账户状态，同时开必然打架（互相覆盖状态原因）。
                    if (v) setRuleEnabled(false)
                  }}
                />
              </div>
              {planEnabled && (
                <div className='space-y-3'>
                  <div className='space-y-1.5'>
                    <Label className='text-xs'>{t('Plan provider')}</Label>
                    <Select
                      items={CODING_PLAN_PROVIDER_OPTIONS.map((option) => ({
                        value: option.value,
                        label: t(option.label),
                      }))}
                      value={planProvider}
                      onValueChange={(v) => v && setPlanProvider(v)}
                    >
                      <SelectTrigger size='sm' className='w-full'>
                        <SelectValue>
                          {(value) => (
                            <CodingPlanProviderLabel
                              provider={String(value ?? '')}
                            />
                          )}
                        </SelectValue>
                      </SelectTrigger>
                      <SelectContent alignItemWithTrigger={false}>
                        {CODING_PLAN_PROVIDER_OPTIONS.map((option) => (
                          <SelectItem key={option.value} value={option.value}>
                            <CodingPlanProviderLabel provider={option.value} />
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className='space-y-1.5'>
                    <Label className='text-xs'>
                      {t('Plan key (optional)')}
                    </Label>
                    <Input
                      value={planKey}
                      onChange={(e) => {
                        setPlanKey(e.target.value)
                        setPlanKeyTouched(true)
                      }}
                      placeholder={t('Leave empty to use this account key')}
                      className='font-mono text-xs'
                    />
                    {planProvider === 'muwapi' ? (
                      <p className='text-muted-foreground text-xs'>
                        {t(
                          'MuwAPI needs a user access token (Settings → Access tokens), not an sk- API key'
                        )}
                      </p>
                    ) : null}
                    {planProvider === 'opendesign' ? (
                      <div className='flex items-start justify-between gap-2'>
                        <div className='space-y-0.5'>
                          <p className='text-muted-foreground text-xs'>
                            {t(
                              'OpenDesign needs a console session, not a model API key.'
                            )}
                          </p>
                          {authorizedInfo?.account ? (
                            <p className='text-xs text-emerald-600 dark:text-emerald-400'>
                              {t(
                                'Authorized {{account}} · session expires {{date}}',
                                {
                                  account: authorizedInfo.account,
                                  date: formatSessionExpiry(
                                    authorizedInfo.expiresAt
                                  ),
                                }
                              )}
                            </p>
                          ) : null}
                        </div>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          onClick={() => setAuthorizeOpen(true)}
                        >
                          {t('Authorize')}
                        </Button>
                        <OpenDesignAuthorizeDialog
                          open={authorizeOpen}
                          onOpenChange={setAuthorizeOpen}
                          onAuthorized={(credential, probe) => {
                            setPlanKey(credential)
                            setPlanKeyTouched(true)
                            setAuthorizedInfo({
                              account: probe.account,
                              expiresAt: probe.session_expires_at,
                            })
                          }}
                        />
                      </div>
                    ) : null}
                  </div>
                  <div className='flex items-center justify-between'>
                    <div className='space-y-0.5'>
                      <p className='text-sm font-medium'>{t('Auto control')}</p>
                      <p className='text-muted-foreground text-xs'>
                        {t(
                          'Disable the account when quota runs out, restore when it recovers.'
                        )}
                      </p>
                    </div>
                    <Switch
                      aria-label={t('Auto control')}
                      checked={planAutoControl}
                      onCheckedChange={setPlanAutoControl}
                    />
                  </div>
                  {planAutoControl && (
                    <div className='grid grid-cols-2 gap-3'>
                      <div className='space-y-1.5'>
                        <Label className='text-xs'>
                          {t('Disable threshold (%)')}
                        </Label>
                        <Input
                          type='number'
                          value={planDisableThreshold}
                          onChange={(e) =>
                            setPlanDisableThreshold(Number(e.target.value))
                          }
                        />
                      </div>
                      <div className='space-y-1.5'>
                        <Label className='text-xs'>
                          {t('Restore threshold (%)')}
                        </Label>
                        <Input
                          type='number'
                          value={planEnableThreshold}
                          onChange={(e) =>
                            setPlanEnableThreshold(Number(e.target.value))
                          }
                        />
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>

            {isEdit && (
              <div className='flex items-center justify-between rounded-lg border p-3'>
                <div className='space-y-0.5'>
                  <p className='text-sm font-medium'>{t('Status')}</p>
                  <p className='text-muted-foreground text-xs'>
                    {t('Disabled accounts are skipped by every bound channel.')}
                  </p>
                </div>
                <Select
                  items={[
                    { value: '1', label: t('Enabled') },
                    { value: '2', label: t('Manually Disabled') },
                    // 账户可能被套餐自动停用（status=3）：选项缺失时触发器会裸渲染原始值
                    { value: '3', label: t('Auto Disabled') },
                  ]}
                  value={String(status)}
                  onValueChange={(v) => setStatus(Number(v))}
                >
                  <SelectTrigger size='sm' className='w-32'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectItem value='1'>{t('Enabled')}</SelectItem>
                    <SelectItem value='2'>{t('Manually Disabled')}</SelectItem>
                    <SelectItem value='3'>{t('Auto Disabled')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            )}

            {isEdit && (
              <div className='space-y-1.5 rounded-lg border p-3'>
                <div className='flex items-center justify-between'>
                  <p className='text-sm font-medium'>{t('Referenced by')}</p>
                  <Link
                    to='/channels'
                    className='text-primary inline-flex items-center gap-1 text-xs hover:underline'
                  >
                    <ExternalLink className='size-3' />
                    {t('Manage in Channels')}
                  </Link>
                </div>
                {refs && refs.length > 0 ? (
                  <div className='flex flex-col gap-0.5'>
                    {refs.map((ref) => (
                      <span
                        key={ref.id}
                        className='text-muted-foreground text-xs'
                      >
                        #{ref.id} {ref.name}
                      </span>
                    ))}
                  </div>
                ) : (
                  <p className='text-muted-foreground text-xs'>
                    {t('No channel references this account yet.')}
                  </p>
                )}
              </div>
            )}
          </div>
        )}
        <div className='flex justify-between gap-2 border-t px-4 py-3'>
          <div>
            {isEdit && (
              <Button
                variant='ghost'
                className='text-destructive hover:text-destructive'
                disabled={deleteMutation.isPending}
                onClick={() => {
                  const count = refs?.length ?? 0
                  if (count > 0) {
                    toast.error(t('Account is referenced by channels'))
                    return
                  }
                  setDeleteConfirmOpen(true)
                }}
              >
                {t('Delete')}
              </Button>
            )}
          </div>
          <div className='flex gap-2'>
            <Button variant='outline' onClick={() => onOpenChange(false)}>
              {t('Cancel')}
            </Button>
            <Button
              onClick={() => saveMutation.mutate()}
              disabled={
                saveMutation.isPending ||
                !name.trim() ||
                (!isEdit && key.trim() === '' && !emptyKeyAllowed)
              }
            >
              {saveMutation.isPending ? t('Saving...') : t('Save')}
            </Button>
          </div>
        </div>
      </SheetContent>
      <ConfirmDialog
        open={deleteConfirmOpen}
        onOpenChange={setDeleteConfirmOpen}
        title={t('Delete Account')}
        desc={t('Delete account "{{name}}"? This cannot be undone.', {
          name: name.trim() || `#${accountId}`,
        })}
        confirmText={t('Delete')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (accountId === null) return
          deleteMutation.mutate(accountId)
        }}
      />
    </Sheet>
  )
}
