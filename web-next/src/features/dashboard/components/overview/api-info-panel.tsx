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
import { Route } from 'lucide-react'
import { useState, useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  testUrlLatency,
  getDefaultPingStatus,
} from '@/features/dashboard/lib/api-info'
import type { PingStatusMap, ApiInfoItem } from '@/features/dashboard/types'
import { useStatus } from '@/hooks/use-status'
import { personalApiUrls, publicApiUrls } from '@/lib/api-address'
import { useAuthStore } from '@/stores/auth-store'

import { PanelWrapper } from '../ui/panel-wrapper'
import { ApiInfoItemComponent } from './api-info-item'

export function ApiInfoPanel() {
  const { t } = useTranslation()
  const { status, loading } = useStatus()
  const user = useAuthStore((state) => state.auth.user)

  // 面板展示的是当前账号自己的专属地址：模型接口只接受 <label>.<母域>，
  // 站点地址对所有账号相同、调不了模型，不再出现在这里。
  const list = useMemo<ApiInfoItem[]>(
    () =>
      (() => {
        const items: ApiInfoItem[] = personalApiUrls(user).map(
          (url, index) => ({
            url,
            route:
              index === 0 ? t('Your API address') : t('Backup API address'),
            description: t(
              'Only API keys of this account work on this address'
            ),
            color: index === 0 ? 'green' : 'blue',
          })
        )
        // 未开强制时母域也能用：它是公共地址，不属于某个账号。
        for (const url of publicApiUrls(status)) {
          items.push({
            url,
            route: t('Public API address'),
            description: t('Any account key works on this address'),
            color: 'blue',
          })
        }
        return items
      })(),
    [t, user, status]
  )

  const [pingStatus, setPingStatus] = useState<PingStatusMap>({})

  const handleTest = useCallback(async (url: string) => {
    setPingStatus((prev) => ({
      ...prev,
      [url]: { latency: null, testing: true, error: false },
    }))

    const result = await testUrlLatency(url)
    setPingStatus((prev) => ({ ...prev, [url]: result }))
  }, [])

  return (
    <PanelWrapper
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='info' size='sm'>
            <Route />
          </IconBadge>
          {t('API Addresses')}
        </span>
      }
      description={t('Your dedicated API addresses and latency checks')}
      loading={Boolean(status) && loading}
      empty={list.length === 0}
      emptyMessage={t(
        'Your account has no dedicated API address yet. Contact the administrator.'
      )}
      height='h-72'
      contentClassName='p-0'
    >
      <ScrollArea className='h-72'>
        <div>
          {list.map((item: ApiInfoItem, idx: number) => (
            <div
              key={item.url}
              className={
                idx < list.length - 1 ? 'border-border/60 border-b' : ''
              }
            >
              <ApiInfoItemComponent
                item={item}
                status={pingStatus[item.url] || getDefaultPingStatus()}
                onTest={handleTest}
              />
            </div>
          ))}
        </div>
      </ScrollArea>
    </PanelWrapper>
  )
}
