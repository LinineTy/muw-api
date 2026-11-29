// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'

import * as api from './api'
import type { ModelGroup } from './types'

/** 用户组 → 可用模型组：每个用户组一张卡，卡上把全部模型组平铺出来（勾上即可用）。 */
export function UserGroupModelGroups({
  groups,
  userGroups,
}: {
  groups: ModelGroup[]
  userGroups: string[]
}) {
  const { t } = useTranslation()

  return (
    <div className='space-y-3 rounded-lg border p-4'>
      <div className='text-sm font-medium'>
        {t('Model groups available to each user group')}
      </div>
      <p className='text-muted-foreground text-sm'>
        {t('Checked groups become usable for everyone in that user group')}
      </p>
      <div className='grid gap-3 md:grid-cols-2 xl:grid-cols-3'>
        {userGroups.map((name) => (
          <UserGroupCard key={name} name={name} groups={groups} />
        ))}
      </div>
    </div>
  )
}

function UserGroupCard({
  name,
  groups,
}: {
  name: string
  groups: ModelGroup[]
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [ids, setIds] = useState<number[]>([])

  const query = useQuery({
    queryKey: ['model-groups', 'user-group-groups', name],
    queryFn: () => api.getUserGroupModelGroups(name),
  })

  useEffect(() => {
    setIds(query.data?.data ?? [])
  }, [query.data])

  const save = useMutation({
    mutationFn: () => api.saveUserGroupModelGroups(name, ids),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      void queryClient.invalidateQueries({
        queryKey: ['model-groups', 'user-group-groups', name],
      })
    },
    onError: () => toast.error(t('Request failed')),
  })

  return (
    <div className='flex flex-col gap-3 rounded-lg border p-3'>
      <div className='flex items-center justify-between'>
        <span className='text-sm font-medium'>
          {name}
          <span className='text-primary ml-2 text-xs'>
            {ids.length > 0 ? `${ids.length} ${t('selected')}` : ''}
          </span>
        </span>
        <Button
          size='sm'
          variant='outline'
          disabled={save.isPending || query.isLoading}
          onClick={() => save.mutate()}
        >
          {t('Save')}
        </Button>
      </div>
      <div className='flex flex-wrap gap-1'>
        {groups.map((group) => {
          const on = ids.includes(group.id)
          return (
            <button
              key={group.id}
              type='button'
              aria-pressed={on}
              className={
                on
                  ? 'bg-primary text-primary-foreground border-primary inline-flex h-6 items-center gap-1 rounded-md border px-2 text-xs font-medium shadow-sm'
                  : 'border-border text-muted-foreground hover:text-foreground inline-flex h-6 items-center gap-1 rounded-md border px-2 text-xs'
              }
              onClick={() =>
                setIds((prev) =>
                  prev.includes(group.id)
                    ? prev.filter((id) => id !== group.id)
                    : [...prev, group.id]
                )
              }
            >
              {on && <Check className='size-3' />}
              {group.name}
            </button>
          )
        })}
      </div>
    </div>
  )
}
