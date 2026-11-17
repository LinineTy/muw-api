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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { MobileToggleMenu, ToggleMenuItem, TogglePill } from '@/components/ui/responsive-toggle'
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
import { useApiInfo } from '@/features/dashboard/hooks/use-status-data'
import { useStatus } from '@/hooks/use-status'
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
  const { items } = useApiInfo()
  const user = useAuthStore((state) => state.auth.user)
  const serverAddress =
    (typeof status?.server_address === 'string' &&
      status.server_address.trim()) ||
    ''
  // 专属地址放在最前：账号有 label 且后台配了 API 母域时才出现。
  // 所有母域共用同一个 label：第一个母域是主地址，其余为备用地址。
  let apiDomains: string[] = []
  if (user?.api_domains?.length) {
    apiDomains = user.api_domains
  } else if (user?.api_domain) {
    apiDomains = [user.api_domain]
  }
  const personalAddress =
    user?.api_label && apiDomains.length
      ? apiDomains.map((domain, index) => ({
          url: `https://${user.api_label}.${domain}`,
          route: index === 0 ? t('Your API address') : t('Backup API address'),
          description: t(
            'Only API keys of this account work on this address'
          ),
        }))
      : []
  const fallbackAddresses = items.length
    ? items
    : [
        {
          url: serverAddress || window.location.origin,
          route: serverAddress ? t('Default API address') : t('Current domain'),
          description: '',
        },
      ]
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
            </ItemGroup>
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
