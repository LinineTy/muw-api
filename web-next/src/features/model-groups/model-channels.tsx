// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import * as api from './api'
import type { ModelGroup } from './types'

/** 模型 × 渠道：渠道是全局模型池，这里为每个模型挑"这个组能用哪些渠道"。
 *  点一下就存（整集合覆盖）；挑中的渠道才为这个组服务这个模型。 */
export function ModelChannels({ group }: { group: ModelGroup }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [keyword, setKeyword] = useState('')
  // 正在保存 / 已点但还没回来的选择：以它为准显示，避免来回闪
  const [pending, setPending] = useState<Record<string, number[]>>({})

  const query = useQuery({
    queryKey: ['model-groups', 'group-channels', group.id],
    queryFn: () => api.listModelGroupChannels(group.id),
  })
  // 挂载了但没有任何渠道服务的模型，后端历史版本会给出 null；
  // 这里统一兜成空数组，否则下面的 filter/map 会整页崩。
  const rows = (query.data?.data ?? []).map((row) => ({
    ...row,
    channels: row.channels ?? [],
  }))

  const save = useMutation({
    mutationFn: (vars: { model: string; ids: number[] }) =>
      api.saveModelGroupModelChannels({
        model_group_id: group.id,
        model_name: vars.model,
        channel_ids: vars.ids,
      }),
    onSuccess: (res, vars) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      setPending((prev) => {
        const next = { ...prev }
        delete next[vars.model]
        return next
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

  const selectedIds = (row: api.ModelChannelsView) =>
    pending[row.model_name] ??
    row.channels.filter((c) => c.enabled).map((c) => c.channel_id)

  const toggle = (row: api.ModelChannelsView, channelId: number) => {
    const current = selectedIds(row)
    const next = current.includes(channelId)
      ? current.filter((id) => id !== channelId)
      : [...current, channelId].sort((a, b) => a - b)
    setPending((prev) => ({ ...prev, [row.model_name]: next }))
    save.mutate({ model: row.model_name, ids: next })
  }

  const selectAll = (row: api.ModelChannelsView, all: boolean) => {
    const next = all ? row.channels.map((c) => c.channel_id) : []
    setPending((prev) => ({ ...prev, [row.model_name]: next }))
    save.mutate({ model: row.model_name, ids: next })
  }

  const filtered = useMemo(() => {
    const term = keyword.trim().toLowerCase()
    if (term === '') return rows
    return rows.filter((row) => row.model_name.toLowerCase().includes(term))
  }, [rows, keyword])

  return (
    <div className='space-y-3'>
      <div className='flex items-center justify-between gap-2'>
        <p className='text-muted-foreground text-sm'>
          {t('Pick the channels that serve each model for this group')}
        </p>
        <Input
          className='h-8 w-56'
          value={keyword}
          placeholder={t('Search models')}
          onChange={(event) => setKeyword(event.target.value)}
        />
      </div>

      {filtered.length === 0 ? (
        <p className='text-muted-foreground text-sm'>
          {t('No models mounted yet')}
        </p>
      ) : (
        <div className='divide-y rounded-lg border'>
          {filtered.map((row) => {
            const selected = selectedIds(row)
            return (
              <div
                key={row.model_name}
                className='flex flex-wrap items-center gap-2 px-3 py-2'
              >
                <span className='min-w-56 font-mono text-xs'>
                  {row.model_name}
                </span>
                <span
                  className={
                    selected.length > 0
                      ? 'text-primary text-xs font-medium'
                      : 'text-muted-foreground text-xs'
                  }
                >
                  {selected.length}/{row.channels.length}
                </span>
                <div className='flex flex-wrap gap-1'>
                  {row.channels.map((channel) => {
                    const on = selected.includes(channel.channel_id)
                    return (
                      <button
                        key={channel.channel_id}
                        type='button'
                        aria-pressed={on}
                        className={
                          on
                            ? 'bg-primary text-primary-foreground border-primary inline-flex h-6 items-center gap-1 rounded-md border px-2 text-xs font-medium shadow-sm'
                            : 'border-border text-muted-foreground hover:text-foreground inline-flex h-6 items-center gap-1 rounded-md border px-2 text-xs'
                        }
                        onClick={() => toggle(row, channel.channel_id)}
                      >
                        {on && <Check className='size-3' />}#
                        {channel.channel_id}
                        {channel.channel_name ? ` ${channel.channel_name}` : ''}
                        {channel.status !== 1 && (
                          <span className='bg-destructive/15 text-destructive ml-1 rounded px-1 text-[10px]'>
                            {t('Disabled')}
                          </span>
                        )}
                      </button>
                    )
                  })}
                  {row.channels.length > 1 && (
                    <Button
                      type='button'
                      size='sm'
                      variant='ghost'
                      className='h-6 px-2 text-xs'
                      onClick={() =>
                        selectAll(row, selected.length < row.channels.length)
                      }
                    >
                      {selected.length < row.channels.length
                        ? t('All')
                        : t('Clear')}
                    </Button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
