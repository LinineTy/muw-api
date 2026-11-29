// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import * as api from './api'
import type { ModelGroup } from './types'

/** 挂载的模型：由渠道声明自动派生（有渠道供它就会出现），这里只留一个开关 ——
 *  关掉 = 这个组不给用，不删行、不动"服务渠道"的勾选，再打开就回到关之前。 */
export function MountModels({ group }: { group: ModelGroup }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  // 正在保存的选择：以它为准显示，避免来回闪
  const [pending, setPending] = useState<Record<string, boolean>>({})

  const query = useQuery({
    queryKey: ['model-groups', 'models', group.id],
    queryFn: () => api.getModelGroupModels(group.id),
  })
  const rows = query.data?.data ?? []

  const save = useMutation({
    mutationFn: (vars: { model: string; enabled: boolean }) =>
      api.toggleModelGroupMount(group.id, vars.model, vars.enabled),
    onSuccess: (res, vars) => {
      setPending((prev) => {
        const next = { ...prev }
        delete next[vars.model]
        return next
      })
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      void queryClient.invalidateQueries({
        queryKey: ['model-groups', 'models', group.id],
      })
      void queryClient.invalidateQueries({
        queryKey: ['model-groups', 'group-channels', group.id],
      })
    },
    onError: (_error, vars) => {
      setPending((prev) => {
        const next = { ...prev }
        delete next[vars.model]
        return next
      })
      toast.error(t('Request failed'))
    },
  })

  const isOn = (row: api.ModelGroupMount) =>
    pending[row.model_name] ?? row.enabled

  const toggle = (row: api.ModelGroupMount) => {
    const next = !isOn(row)
    setPending((prev) => ({ ...prev, [row.model_name]: next }))
    save.mutate({ model: row.model_name, enabled: next })
  }

  return (
    <div className='space-y-3'>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Models appear here as long as a channel serves them; turn one off to stop this group from using it'
        )}
      </p>
      {rows.length === 0 ? (
        <p className='text-muted-foreground text-sm'>
          {t('No models mounted yet')}
        </p>
      ) : (
        <div className='flex flex-wrap gap-1'>
          {rows.map((row) => {
            const on = isOn(row)
            return (
              <button
                key={row.model_name}
                type='button'
                aria-pressed={on}
                title={on ? t('Click to turn off') : t('Click to turn on')}
                className={
                  on
                    ? 'bg-primary text-primary-foreground border-primary inline-flex h-7 items-center gap-1 rounded-md border px-2 font-mono text-xs font-medium shadow-sm'
                    : 'border-border text-muted-foreground hover:text-foreground inline-flex h-7 items-center gap-1 rounded-md border px-2 font-mono text-xs line-through'
                }
                onClick={() => toggle(row)}
              >
                {on && <Check className='size-3' />}
                {row.model_name}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
