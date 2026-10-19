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
import { Check, TriangleAlert, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverTrigger,
  PopoverContent,
  PopoverTitle,
  PopoverDescription,
} from '@/components/ui/popover'

import type { Model } from '../types'

const BLOCKING_LABELS: Record<string, string> = {
  metadata_disabled: 'Metadata disabled',
  no_channel: 'No channel declares this model',
  no_enabled_channel: 'Every declaring channel is disabled',
  not_mounted: 'Not mounted in any model group',
  no_assignment: 'No channel is picked for it in its groups',
  no_account: 'Every bound account is disabled',
}

/** 逐项体检：元数据 → 渠道声明 → 渠道启用 → 组内挂载 → 组内勾选 → 账户可用。 */
function AvailabilityChecklist(props: { model: Model }) {
  const { t } = useTranslation()
  const av = props.model.availability
  if (!av) {
    return null
  }
  // 后端老版本可能给 null，别让 .length/.join 把整页打崩
  const groups = av.mounted_groups ?? []
  const blocking = av.blocking ?? []
  const items = [
    { ok: av.metadata_enabled, label: t('Metadata enabled') },
    {
      ok: av.declared_channels > 0,
      label: t('Channels declared'),
      detail: String(av.declared_channels),
    },
    {
      ok: av.enabled_channels > 0,
      label: t('Channels enabled'),
      detail: String(av.enabled_channels),
    },
    {
      ok: groups.length > 0,
      label: t('Mounted groups'),
      detail: groups.join(', ') || '—',
    },
    {
      ok: av.assigned_channels > 0,
      label: t('Channels picked in groups'),
      detail: String(av.assigned_channels),
    },
    {
      ok: av.bound_accounts === 0 || av.usable_accounts > 0,
      label: t('Usable accounts'),
      detail: `${av.usable_accounts}/${av.bound_accounts}`,
    },
  ]
  return (
    <div className='space-y-1.5'>
      {items.map((item) => (
        <div key={item.label} className='flex items-center gap-2 text-sm'>
          {item.ok ? (
            <Check className='size-3.5 shrink-0 text-emerald-600' />
          ) : (
            <X className='size-3.5 shrink-0 text-destructive' />
          )}
          <span className={item.ok ? '' : 'text-destructive'}>
            {item.label}
          </span>
          {item.detail !== undefined && (
            <span className='text-muted-foreground ml-auto font-mono text-xs'>
              {item.detail}
            </span>
          )}
        </div>
      ))}
      {blocking.length > 0 && (
        <div className='border-destructive/30 bg-destructive/5 mt-2 rounded-md border px-2 py-1.5 text-xs'>
          <span className='font-medium'>{t('Missing:')}</span>{' '}
          {blocking.map((code) => t(BLOCKING_LABELS[code] ?? code)).join(' / ')}
        </div>
      )}
    </div>
  )
}

export function ModelSquareStatus(props: { model: Model; detail?: boolean }) {
  const { t } = useTranslation()
  let label: string
  let description: string
  let variant: StatusVariant = 'neutral'
  switch (props.model.square_state) {
    case 'visible':
      label = t('Displayed')
      description = t(
        'Visible only to users with access to the model’s groups.'
      )
      variant = 'success'
      break
    case 'hidden':
      label = t('Listing hidden')
      description = t('Hidden from the model square by metadata policy.')
      break
    case 'partial':
      label = t('Partly shown')
      description = t(
        'Some matching models are hidden or have no available channel.'
      )
      variant = 'warning'
      break
    case 'unavailable':
      label = t('Unavailable')
      variant = 'warning'
      description = t(
        'No channel is currently available. This model will not appear in the model square.'
      )
      if (props.model.configured_channel_count === 0) {
        description = t(
          'No channel is configured. This model will not appear in the model square.'
        )
        if (props.model.name_rule !== 0) {
          description = t(
            'No configured channel models match this metadata rule.'
          )
        }
      }
      break
    default:
      return <span className='text-muted-foreground'>—</span>
  }
  const badge = (
    <StatusBadge
      variant={variant}
      label={label}
      icon={variant === 'warning' ? TriangleAlert : undefined}
      copyable={false}
      title={undefined}
    />
  )
  if (props.detail) {
    return (
      <div className='space-y-2'>
        {badge}
        <p className='text-muted-foreground text-sm'>{description}</p>
        <AvailabilityChecklist model={props.model} />
      </div>
    )
  }
  return (
    <Popover>
      <PopoverTrigger
        render={
          <Button
            variant='ghost'
            size='sm'
            title={description}
            aria-description={description}
            className='h-auto max-w-full min-w-0 cursor-pointer border-0 p-0'
          />
        }
      >
        {badge}
      </PopoverTrigger>
      <PopoverContent
        role='dialog'
        className='w-80 max-w-[calc(100vw-2rem)] break-words whitespace-normal'
        collisionPadding={16}
      >
        <PopoverTitle>{label}</PopoverTitle>
        <PopoverDescription>{description}</PopoverDescription>
        <div className='mt-2'>
          <AvailabilityChecklist model={props.model} />
        </div>
      </PopoverContent>
    </Popover>
  )
}
