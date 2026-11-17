// @muw-owned
import { useQuery } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { getUser, searchUsers } from '@/features/users/api'
import { cn } from '@/lib/utils'

/**
 * 按关键字挑一个用户，回传 `user.id`。
 *
 * 管理员指定某个人（兑换码的领取人、渠道黑名单等）时不该只知道对方的数字 ID：
 * 这里给搜索 + 结果列表，选中后显示 `#id 用户名` 的标签，可清除。
 * 纯数字输入会额外给一条「使用用户 ID n」—— 用户名记不住或账号搜不到时还能按 ID 指定。
 */
export function UserSearchSelect({
  id,
  value,
  onChange,
  placeholder,
  className,
}: {
  id?: string
  value: number
  onChange: (userId: number) => void
  placeholder?: string
  className?: string
}) {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [debounced, setDebounced] = useState('')

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(keyword.trim()), 300)
    return () => clearTimeout(timer)
  }, [keyword])

  const optionsQuery = useQuery({
    queryKey: ['users', 'search', 'select', debounced],
    queryFn: () => searchUsers({ keyword: debounced, page_size: 20 }),
    enabled: debounced.length > 0,
    staleTime: 30_000,
  })
  const options = optionsQuery.data?.data?.items ?? []

  const selectedQuery = useQuery({
    queryKey: ['user', 'by-id', value],
    queryFn: () => getUser(value),
    enabled: value > 0,
    staleTime: 60_000,
  })
  const selected = selectedQuery.data?.data

  const rawId = /^\d+$/.test(debounced) ? Number.parseInt(debounced, 10) : 0
  const showsRawId = rawId > 0 && !options.some((user) => user.id === rawId)

  const pick = (userId: number) => {
    onChange(userId)
    setKeyword('')
  }

  return (
    <div className={cn('space-y-1.5', className)}>
      {value > 0 ? (
        <div className='flex items-center gap-2 text-xs'>
          <Badge variant='outline'>
            {selected ? `#${value} ${selected.username}` : `#${value}`}
          </Badge>
          <button
            type='button'
            className='hover:bg-muted/60 flex items-center gap-0.5 rounded-full border border-transparent px-2 py-0.5'
            onClick={() => {
              onChange(0)
              setKeyword('')
            }}
          >
            <X className='size-3' aria-hidden='true' />
            {t('Clear')}
          </button>
        </div>
      ) : null}

      <Input
        id={id}
        value={keyword}
        placeholder={placeholder ?? t('Search username or ID')}
        onChange={(event) => setKeyword(event.target.value)}
      />

      {(options.length > 0 || showsRawId) && (
        <ul className='max-h-40 overflow-auto rounded-md border'>
          {showsRawId ? (
            <li>
              <button
                type='button'
                className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                onClick={() => pick(rawId)}
              >
                {t('Use user ID {{id}}', { id: rawId })}
              </button>
            </li>
          ) : null}
          {options.map((user) => (
            <li key={user.id}>
              <button
                type='button'
                className='hover:bg-accent w-full px-2 py-1 text-left text-sm'
                onClick={() => pick(user.id)}
              >
                {`#${user.id} ${user.username}`}
                {user.display_name && user.display_name !== user.username ? (
                  <span className='text-muted-foreground ml-1 text-xs'>
                    {user.display_name}
                  </span>
                ) : null}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
