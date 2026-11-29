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
import { ChevronDown, Globe, ListChecks, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemTitle,
} from '@/components/ui/item'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  MobileToggleMenu,
  ToggleMenuItem,
  TogglePill,
} from '@/components/ui/responsive-toggle'
import { Separator } from '@/components/ui/separator'
import { useStatus } from '@/hooks/use-status'
import {
  personalApiUrls,
  publicApiUrls,
  siteAddress,
  siteApiDomains,
} from '@/lib/api-address'
import {
  endpointAvailability,
  RELAY_ENDPOINTS,
  type RelayEndpointId,
} from '@/lib/endpoints'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { useApiKeys } from './api-keys-provider'

export function ApiKeysPrimaryButtons({
  batchMode,
  onBatchModeChange,
}: {
  batchMode: boolean
  onBatchModeChange: (checked: boolean) => void
}) {
  const { t } = useTranslation()
  const { setOpen } = useApiKeys()
  const { status, loading } = useStatus()
  const user = useAuthStore((state) => state.auth.user)
  const serverAddress = siteAddress(status)
  // 站点开放了哪些接口：管理端关掉的端点在这里也能看到，省得用户拿 403 自己试
  const endpointOpen = endpointAvailability(status)
  const [selectedEndpointId, setSelectedEndpointId] =
    useState<RelayEndpointId>('chat_completions')
  const selectedEndpoint =
    RELAY_ENDPOINTS.find((endpoint) => endpoint.id === selectedEndpointId) ??
    RELAY_ENDPOINTS[0]
  const selectedEndpointOpen = endpointOpen[selectedEndpoint.id]
  // 专属地址放在最前：所有母域共用同一个 label，第一个母域是主地址，其余为备用地址。
  const personalAddress = personalApiUrls(user).map((url, index) => ({
    url,
    route: index === 0 ? t('Your API address') : t('Backup API address'),
    description: t('Only API keys of this account work on this address'),
  }))
  // 站点启用专属域后面板域调不了模型，只有未分域时才把站点地址当兜底。
  const fallbackAddresses: {
    url: string
    route: string
    description: string
  }[] = []
  // 母域本身（未开强制时）也能用：不带前缀，任何账号的密钥都行。
  for (const url of publicApiUrls(status)) {
    fallbackAddresses.push({
      url,
      route: t('Public API address'),
      description: t('Any account key works on this address'),
    })
  }
  if (siteApiDomains(status).length === 0) {
    fallbackAddresses.push({
      url: serverAddress || window.location.origin,
      route: serverAddress ? t('Default API address') : t('Current domain'),
      description: '',
    })
  }
  const addresses = [...personalAddress, ...fallbackAddresses]

  return (
    <div className='flex flex-wrap gap-2'>
      <TogglePill
        id='api-keys-batch-mode'
        label={t('Batch Operations')}
        icon={<ListChecks className='text-muted-foreground h-4 w-4' />}
        checked={batchMode}
        onCheckedChange={onBatchModeChange}
      />
      <Popover>
        <PopoverTrigger render={<Button variant='outline' size='sm' />}>
          <Globe aria-hidden='true' />
          {t('API Addresses')}
          <ChevronDown aria-hidden='true' />
        </PopoverTrigger>
        <PopoverContent
          align='end'
          className='max-h-[min(28rem,var(--available-height))] w-96 max-w-[calc(100vw-2rem)] overflow-y-auto'
        >
          <PopoverTitle>{t('API Addresses')}</PopoverTitle>
          {loading ? (
            <LoadingState inline size='sm' message={t('Loading...')} />
          ) : (
            <ItemGroup>
              {addresses.map((address) => (
                <Item
                  key={address.url}
                  role='listitem'
                  variant='muted'
                  size='xs'
                  className='flex-nowrap items-start'
                >
                  <ItemContent className='min-w-0 gap-1'>
                    <ItemTitle className='line-clamp-none break-all'>
                      {address.route}
                    </ItemTitle>
                    <code className='text-xs break-all select-text'>
                      {address.url}
                    </code>
                    {address.description && (
                      <ItemDescription className='line-clamp-none break-words'>
                        {address.description}
                      </ItemDescription>
                    )}
                  </ItemContent>
                  <ItemActions>
                    <CopyButton
                      value={address.url}
                      size='sm'
                      tooltip={t('Copy API URL')}
                      aria-label={`${t('Copy API URL')}: ${address.url}`}
                    />
                  </ItemActions>
                </Item>
              ))}
              {addresses.length === 0 && (
                <p className='text-muted-foreground px-1 py-2 text-xs'>
                  {t(
                    'Your account has no dedicated API address yet. Contact the administrator.'
                  )}
                </p>
              )}
            </ItemGroup>
          )}
          {!loading && (
            <>
              <Separator />
              <div className='space-y-2'>
                <p className='text-xs font-medium'>
                  {t('Endpoints open on this site')}
                </p>
                <div className='flex flex-wrap gap-1.5'>
                  {RELAY_ENDPOINTS.map((endpoint) => {
                    const enabled = endpointOpen[endpoint.id]
                    const selected = endpoint.id === selectedEndpoint.id
                    return (
                      <button
                        key={endpoint.id}
                        type='button'
                        aria-pressed={selected}
                        onClick={() => setSelectedEndpointId(endpoint.id)}
                        className={cn(
                          'flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs transition-colors',
                          selected
                            ? 'border-foreground text-foreground font-medium'
                            : 'border-border/60 text-muted-foreground hover:bg-muted'
                        )}
                      >
                        <span
                          aria-hidden='true'
                          className={cn(
                            'size-1.5 shrink-0 rounded-full',
                            enabled ? 'bg-emerald-500' : 'bg-red-500'
                          )}
                        />
                        {t(endpoint.label)}
                      </button>
                    )
                  })}
                </div>
                <div className='border-border/60 space-y-1 rounded-lg border px-3 py-2'>
                  <p className='text-xs'>{t(selectedEndpoint.description)}</p>
                  <div className='space-y-0.5'>
                    {selectedEndpoint.paths.map((path) => (
                      <code
                        key={path}
                        className='text-muted-foreground block text-[11px] break-words'
                      >
                        {path}
                      </code>
                    ))}
                  </div>
                  <p
                    className={cn(
                      'text-[11px] font-medium',
                      selectedEndpointOpen
                        ? 'text-emerald-600 dark:text-emerald-400'
                        : 'text-destructive'
                    )}
                  >
                    {selectedEndpointOpen
                      ? t('Accepting requests')
                      : t('Not accepting requests')}
                  </p>
                </div>
              </div>
            </>
          )}
        </PopoverContent>
      </Popover>
      <Button size='sm' onClick={() => setOpen('create')}>
        <Plus className='h-4 w-4' />
        {t('Create API Key')}
      </Button>
      <MobileToggleMenu>
        <ToggleMenuItem
          label={t('Batch Operations')}
          icon={<ListChecks className='size-4' />}
          checked={batchMode}
          onCheckedChange={onBatchModeChange}
        />
      </MobileToggleMenu>
    </div>
  )
}
