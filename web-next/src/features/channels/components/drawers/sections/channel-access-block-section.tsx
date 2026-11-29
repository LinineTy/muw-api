// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { listChannelBlockedUsers } from '@/features/channels/api'
import {
  addUserChannelBlock,
  deleteUserChannelBlock,
  searchUsers,
} from '@/features/users/api'
import { formatDateStr } from '@/lib/format'

/**
 * 渠道抽屉里的「禁用该渠道的用户」区块：按渠道反查被拿掉它的用户。
 * 增删仍走用户侧接口（一份数据、一个写入口），这里只是另一个视角。
 */
export function ChannelAccessBlockSection({
  channelId,
}: {
  channelId: number
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [keyword, setKeyword] = useState('')

  const blockedQuery = useQuery({
    queryKey: ['channel-blocked-users', channelId],
    queryFn: () => listChannelBlockedUsers(channelId),
    enabled: channelId > 0,
  })
  const blocked = blockedQuery.data?.items ?? []
  const total = blockedQuery.data?.total ?? blocked.length
  const blockedIds = new Set(blocked.map((row) => row.user_id))

  const searchQuery = useQuery({
    queryKey: ['users', 'search', keyword],
    queryFn: () => searchUsers({ keyword, page_size: 20 }),
    enabled: keyword.trim().length > 0,
  })
  const candidates = (searchQuery.data?.data?.items ?? []).filter(
    (user) => !blockedIds.has(user.id)
  )

  const invalidate = () => {
    void queryClient.invalidateQueries({
      queryKey: ['channel-blocked-users', channelId],
    })
    void queryClient.invalidateQueries({ queryKey: ['user-channel-blocks'] })
  }

  const addMutation = useMutation({
    mutationFn: (userId: number) => addUserChannelBlock(userId, channelId),
    onSuccess: () => {
      toast.success(t('User blocked'))
      setKeyword('')
      invalidate()
    },
    onError: () => toast.error(t('Operation failed')),
  })

  const removeMutation = useMutation({
    mutationFn: (userId: number) => deleteUserChannelBlock(userId, channelId),
    onSuccess: () => {
      toast.success(t('User unblocked'))
      invalidate()
    },
    onError: () => toast.error(t('Operation failed')),
  })

  return (
    <div className='flex flex-col gap-3'>
      <h3 className='text-sm font-medium'>{t('Blocked users')}</h3>
      <p className='text-muted-foreground text-xs'>
        {t(
          'These users are routed around this channel. Nothing else changes: the channel simply does not exist for them.'
        )}
      </p>

      <Input
        className='h-8'
        value={keyword}
        placeholder={t('Search users to block')}
        onChange={(event) => setKeyword(event.target.value)}
      />
      {candidates.length > 0 && (
        <ul className='max-h-40 overflow-auto rounded-md border'>
          {candidates.map((user) => (
            <li key={user.id}>
              <button
                type='button'
                className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                disabled={addMutation.isPending}
                onClick={() => addMutation.mutate(user.id)}
              >
                #{user.id} · {user.username}
                {user.display_name ? ` (${user.display_name})` : ''}
              </button>
            </li>
          ))}
        </ul>
      )}

      {total > blocked.length ? (
        <p className='text-muted-foreground text-xs'>
          {t('Showing the first {{shown}} of {{total}} blocked users', {
            shown: blocked.length,
            total,
          })}
        </p>
      ) : null}

      {blocked.length === 0 ? (
        <p className='text-muted-foreground text-xs'>
          {t('No users are blocked from this channel')}
        </p>
      ) : (
        <div className='flex flex-wrap gap-1.5'>
          {blocked.map((row) => (
            <Badge
              key={row.user_id}
              variant='secondary'
              className='gap-1 font-normal'
            >
              #{row.user_id} {row.username || t('Deleted user')}
              {row.created_at ? (
                <span className='text-muted-foreground text-[10px]'>
                  {formatDateStr(new Date(row.created_at * 1000))}
                </span>
              ) : null}
              <button
                type='button'
                aria-label={t('Remove')}
                className='hover:text-foreground text-muted-foreground disabled:opacity-50'
                disabled={removeMutation.isPending}
                onClick={() => removeMutation.mutate(row.user_id)}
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
