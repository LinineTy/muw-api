// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { MultiSelect } from '@/components/multi-select'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { listChannelOptions } from '@/features/model-groups/api'
import { formatDateStr } from '@/lib/format'

import {
  addUserChannelBlocks,
  deleteUserChannelBlock,
  listUserChannelBlocks,
} from '../api'

/**
 * 用户编辑抽屉里的「渠道禁用」区块：这里加的规则是永久的，命中的渠道对这名字用户
 * 直接从选路候选里消失（不计数、不报错，就像这条渠道不存在）。放回去即恢复。
 */
export function UserChannelBlockSection({ userId }: { userId: number }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [picker, setPicker] = useState<string[]>([])

  const blocksQuery = useQuery({
    queryKey: ['user-channel-blocks', userId],
    queryFn: () => listUserChannelBlocks(userId),
    enabled: userId > 0,
  })
  const channelsQuery = useQuery({
    queryKey: ['channel-options', 'user-channel-blocks'],
    // 渠道数超过 1000 时默认翻页上限会把后面的渠道藏掉，禁用名单必须能选到全部。
    queryFn: () => listChannelOptions(100),
    staleTime: 5 * 60 * 1000,
  })

  const blocks = blocksQuery.data ?? []
  const blockedIds = new Set(blocks.map((block) => block.channel_id))
  const options = (channelsQuery.data ?? [])
    .filter((channel) => !blockedIds.has(channel.id))
    .map((channel) => ({
      value: String(channel.id),
      label: `#${channel.id} ${channel.name}`,
    }))

  const invalidate = () =>
    void queryClient.invalidateQueries({
      queryKey: ['user-channel-blocks', userId],
    })

  const addMutation = useMutation({
    mutationFn: (channelIds: number[]) =>
      addUserChannelBlocks(userId, channelIds),
    onSuccess: () => {
      toast.success(t('Channel blocked'))
      setPicker([])
      invalidate()
    },
    onError: () => toast.error(t('Operation failed')),
  })

  const removeMutation = useMutation({
    mutationFn: (channelId: number) =>
      deleteUserChannelBlock(userId, channelId),
    onSuccess: () => {
      toast.success(t('Channel unblocked'))
      invalidate()
    },
    onError: () => toast.error(t('Operation failed')),
  })

  return (
    <div className='flex flex-col gap-3'>
      <h3 className='text-sm font-medium'>{t('Channel access')}</h3>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Channels listed here are filtered out of routing for this user. Nothing else changes: the channel simply does not exist for them.'
        )}
      </p>

      <div className='flex items-center gap-2'>
        <MultiSelect
          options={options}
          selected={picker}
          onChange={setPicker}
          placeholder={t('Block channels')}
          className='flex-1'
        />
        <Button
          size='sm'
          variant='secondary'
          disabled={picker.length === 0 || addMutation.isPending}
          onClick={() =>
            addMutation.mutate(
              picker.map((value) => Number(value)).filter((id) => id > 0)
            )
          }
        >
          {t('Block selected')}
        </Button>
      </div>

      {blocks.length === 0 ? (
        <p className='text-muted-foreground text-xs'>
          {t('No channels are blocked')}
        </p>
      ) : (
        <div className='flex flex-wrap gap-1.5'>
          {blocks.map((block) => (
            <Badge
              key={block.channel_id}
              variant='secondary'
              className='gap-1 font-normal'
            >
              #{block.channel_id} {block.channel_name}
              {block.created_at ? (
                <span className='text-muted-foreground text-[10px]'>
                  {formatDateStr(new Date(block.created_at * 1000))}
                </span>
              ) : null}
              <button
                type='button'
                aria-label={t('Remove')}
                className='hover:text-foreground text-muted-foreground disabled:opacity-50'
                disabled={removeMutation.isPending}
                onClick={() => removeMutation.mutate(block.channel_id)}
              >
                <X className='h-3 w-3' />
              </button>
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}
