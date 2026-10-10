// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Boxes, Pencil, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import * as api from './api'
import { RateLimits } from './rate-limits'
import type { ModelGroup } from './types'

/** 模型组：用户组 →（可用）模型组 →（挂的）模型；渠道按"渠道 × 模型组 × 模型"逐条分配。
 *  可用 = 模型组挂的模型 ∩ 该模型组可用渠道上已分配的模型 —— 所以关掉某条分配
 *  （例：同一个模型只留给某个渠道）就是这里的开关。 */
export function ModelGroups() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [form, setForm] = useState<{
    id?: number
    name: string
    display_name: string
    remark: string
    enabled: boolean
  } | null>(null)
  const [modelsText, setModelsText] = useState('')
  const [pendingDelete, setPendingDelete] = useState<ModelGroup | null>(null)
  const [userGroup, setUserGroup] = useState('')
  const [userGroupIds, setUserGroupIds] = useState<number[]>([])

  const groupsQuery = useQuery({
    queryKey: ['model-groups'],
    queryFn: api.listModelGroups,
  })
  const groups = groupsQuery.data?.data ?? []
  const selected = groups.find((g) => g.id === selectedId) ?? null

  const modelsQuery = useQuery({
    queryKey: ['model-groups', 'models', selectedId],
    queryFn: () => api.getModelGroupModels(selectedId as number),
    enabled: selectedId !== null,
  })
  const assignmentsQuery = useQuery({
    queryKey: ['model-groups', 'assignments', selectedId],
    queryFn: () => api.listAssignments({ model_group_id: selectedId as number }),
    enabled: selectedId !== null,
  })
  const userGroupsQuery = useQuery({
    queryKey: ['model-groups', 'user-groups'],
    queryFn: api.listUserGroups,
  })
  const userGroupSelection = useQuery({
    queryKey: ['model-groups', 'user-group-groups', userGroup],
    queryFn: () => api.getUserGroupModelGroups(userGroup),
    enabled: userGroup !== '',
  })

  useEffect(() => {
    setModelsText((modelsQuery.data?.data ?? []).join('\n'))
  }, [modelsQuery.data])

  useEffect(() => {
    setUserGroupIds(userGroupSelection.data?.data ?? [])
  }, [userGroupSelection.data])

  const afterChange = (keys: string[]) => {
    for (const key of keys) {
      void queryClient.invalidateQueries({ queryKey: ['model-groups', key] })
    }
    void queryClient.invalidateQueries({ queryKey: ['model-groups'] })
  }

  const saveGroupMutation = useMutation({
    mutationFn: (vars: NonNullable<typeof form>) => api.saveModelGroup(vars),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      setForm(null)
      afterChange(['models', 'assignments'])
    },
    onError: () => toast.error(t('Request failed')),
  })

  const deleteGroupMutation = useMutation({
    mutationFn: (id: number) => api.deleteModelGroup(id),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      setPendingDelete(null)
      setSelectedId(null)
      afterChange(['models', 'assignments'])
    },
    onError: () => toast.error(t('Request failed')),
  })

  const saveModelsMutation = useMutation({
    mutationFn: (vars: { groupId: number; models: string[] }) =>
      api.saveModelGroupModels(vars.groupId, vars.models),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
      afterChange(['models'])
    },
    onError: () => toast.error(t('Request failed')),
  })

  const toggleMutation = useMutation({
    mutationFn: api.toggleAssignment,
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      afterChange(['assignments'])
    },
    onError: () => toast.error(t('Request failed')),
  })

  const saveUserGroupMutation = useMutation({
    mutationFn: () => api.saveUserGroupModelGroups(userGroup, userGroupIds),
    onSuccess: (res) => {
      if (res.success === false) {
        toast.error(res.message ?? t('Request failed'))
        return
      }
      toast.success(t('Saved'))
    },
    onError: () => toast.error(t('Request failed')),
  })

  const userGroupNames = Object.keys(userGroupsQuery.data?.data ?? {})
  const assignments = assignmentsQuery.data?.data ?? []

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <Boxes className='size-4' aria-hidden='true' />
          <span className='truncate'>{t('Model groups')}</span>
          <Badge variant='outline' className='shrink-0'>
            Root
          </Badge>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='ghost'
          size='icon-sm'
          aria-label={t('New')}
          onClick={() =>
            setForm({ name: '', display_name: '', remark: '', enabled: true })
          }
        >
          <Plus className='size-4' />
        </Button>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <div className='space-y-6'>
          {form && (
            <div className='space-y-3 rounded-lg border p-4'>
              <div className='grid gap-3 sm:grid-cols-2'>
                <div className='space-y-1.5'>
                  <Label>{t('Name')}</Label>
                  <Input
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Display name')}</Label>
                  <Input
                    value={form.display_name}
                    onChange={(e) =>
                      setForm({ ...form, display_name: e.target.value })
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Remark')}</Label>
                  <Input
                    value={form.remark}
                    onChange={(e) => setForm({ ...form, remark: e.target.value })}
                  />
                </div>
                <div className='flex items-center gap-2 pt-5'>
                  <Switch
                    checked={form.enabled}
                    onCheckedChange={(value) =>
                      setForm({ ...form, enabled: Boolean(value) })
                    }
                  />
                  <span className='text-sm'>{t('Enabled')}</span>
                </div>
              </div>
              <div className='flex justify-end gap-2'>
                <Button variant='ghost' onClick={() => setForm(null)}>
                  {t('Cancel')}
                </Button>
                <Button
                  disabled={saveGroupMutation.isPending}
                  onClick={() => saveGroupMutation.mutate(form)}
                >
                  {t('Save')}
                </Button>
              </div>
            </div>
          )}

          <StaticDataTable
            data={groups}
            columns={[
              {
                id: 'name',
                header: t('Name'),
                cell: (group) => (
                  <button
                    type='button'
                    className='hover:text-foreground text-left underline-offset-4 hover:underline'
                    onClick={() => setSelectedId(group.id)}
                  >
                    {group.name}
                  </button>
                ),
              },
              {
                id: 'display_name',
                header: t('Display name'),
                cell: (group) => group.display_name,
              },
              {
                id: 'models',
                header: t('Models'),
                className: 'w-24',
                cell: (group) => group.model_count,
              },
              {
                id: 'assignments',
                header: t('Channels'),
                className: 'w-24',
                cell: (group) => group.assignment_count,
              },
              {
                id: 'enabled',
                header: t('Enabled'),
                className: 'w-24',
                cell: (group) =>
                  group.enabled ? (
                    <Badge variant='secondary'>{t('Enabled')}</Badge>
                  ) : (
                    <Badge variant='outline'>{t('Disabled')}</Badge>
                  ),
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'w-24 text-right',
                cell: (group) => (
                  <div className='flex justify-end gap-1'>
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Edit')}
                      onClick={() =>
                        setForm({
                          id: group.id,
                          name: group.name,
                          display_name: group.display_name,
                          remark: group.remark,
                          enabled: group.enabled,
                        })
                      }
                    >
                      <Pencil className='size-4' />
                    </Button>
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Delete')}
                      onClick={() => setPendingDelete(group)}
                    >
                      <Trash2 className='size-4' />
                    </Button>
                  </div>
                ),
              },
            ]}
          />

          {selected === null ? (
            <p className='text-muted-foreground text-sm'>
              {t('Select a model group first')}
            </p>
          ) : (
            <div className='space-y-3 rounded-lg border p-4'>
              <div className='text-sm font-medium'>
                {t('Mounted models')}: {selected.name}
              </div>
              <Textarea
                className='min-h-32 font-mono text-xs'
                value={modelsText}
                placeholder={t('One model per line')}
                onChange={(e) => setModelsText(e.target.value)}
              />
              <div className='flex justify-end'>
                <Button
                  disabled={saveModelsMutation.isPending}
                  onClick={() =>
                    saveModelsMutation.mutate({
                      groupId: selected.id,
                      models: modelsText
                        .split('\n')
                        .map((line) => line.trim())
                        .filter((line) => line !== ''),
                    })
                  }
                >
                  {t('Save')}
                </Button>
              </div>

              <div className='text-sm font-medium'>{t('Channel assignments')}</div>
              <StaticDataTable
                data={assignments}
                columns={[
                  {
                    id: 'channel',
                    header: t('Channels'),
                    cell: (row) => row.channel_name || `#${row.channel_id}`,
                  },
                  { id: 'model', header: t('Models'), cell: (row) => row.model_name },
                  {
                    id: 'enabled',
                    header: t('Enabled'),
                    className: 'w-24',
                    cell: (row) => (
                      <Switch
                        checked={row.enabled}
                        disabled={toggleMutation.isPending}
                        onCheckedChange={(value) =>
                          toggleMutation.mutate({
                            channel_id: row.channel_id,
                            group: row.group_name,
                            model: row.model_name,
                            enabled: Boolean(value),
                          })
                        }
                      />
                    ),
                  },
                ]}
              />
            </div>
          )}

          <RateLimits groups={groups} userGroups={userGroupNames} />

          <div className='space-y-3 rounded-lg border p-4'>
            <div className='text-sm font-medium'>{t('Available model groups')}</div>
            <Select value={userGroup} onValueChange={(value) => setUserGroup(String(value))}>
              <SelectTrigger className='h-9 w-56'>
                <SelectValue placeholder={t('User group')} />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                {userGroupNames.map((name) => (
                  <SelectItem key={name} value={name}>
                    <span className='whitespace-nowrap'>{name}</span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div className='grid gap-2 sm:grid-cols-3'>
              {groups.map((group) => (
                <label key={group.id} className='flex items-center gap-2 text-sm'>
                  <Checkbox
                    checked={userGroupIds.includes(group.id)}
                    disabled={userGroup === ''}
                    onCheckedChange={(value) =>
                      setUserGroupIds((prev) =>
                        value
                          ? [...prev, group.id]
                          : prev.filter((id) => id !== group.id)
                      )
                    }
                  />
                  {group.name}
                </label>
              ))}
            </div>
            <div className='flex justify-end'>
              <Button
                disabled={userGroup === '' || saveUserGroupMutation.isPending}
                onClick={() => saveUserGroupMutation.mutate()}
              >
                {t('Save')}
              </Button>
            </div>
          </div>
        </div>
      </SectionPageLayout.Content>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null)
        }}
        title={t('Delete')}
        desc={pendingDelete ? pendingDelete.name : ''}
        confirmText={t('Delete')}
        destructive
        isLoading={deleteGroupMutation.isPending}
        handleConfirm={() => {
          if (pendingDelete) deleteGroupMutation.mutate(pendingDelete.id)
        }}
      />
    </SectionPageLayout>
  )
}
