// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Boxes, Pencil, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

import * as api from './api'
import { ModelChannels } from './model-channels'
import { RateLimits } from './rate-limits'
import type { ModelGroup } from './types'
import { UserGroupModelGroups } from './user-group-groups'

/** 模型组：用户组 →（可用）模型组 →（挂的）模型；渠道是**全局模型池**，
 *  每个模型组为自己的每个模型挑"能用哪些渠道"。限速按模型 / 渠道 / 用户配。 */
export function ModelGroups() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [tab, setTab] = useState('models')
  const [section, setSection] = useState('groups')
  const [modelsText, setModelsText] = useState('')
  const [pendingDelete, setPendingDelete] = useState<ModelGroup | null>(null)
  const [form, setForm] = useState<{
    id?: number
    name: string
    display_name: string
    remark: string
    enabled: boolean
  } | null>(null)

  const groupsQuery = useQuery({
    queryKey: ['model-groups'],
    queryFn: api.listModelGroups,
  })
  const groups = groupsQuery.data?.data ?? []
  const selected = groups.find((group) => group.id === selectedId) ?? null

  const modelsQuery = useQuery({
    queryKey: ['model-groups', 'models', selectedId],
    queryFn: () => api.getModelGroupModels(selectedId as number),
    enabled: selectedId !== null,
  })
  const mounted = modelsQuery.data?.data ?? []

  const userGroupsQuery = useQuery({
    queryKey: ['model-groups', 'user-groups'],
    queryFn: api.listUserGroups,
  })
  const userGroups = userGroupsQuery.data?.data ?? []

  useEffect(() => {
    setModelsText(mounted.join('\n'))
  }, [mounted])

  const refreshGroups = () => {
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
      refreshGroups()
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
      refreshGroups()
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
      void queryClient.invalidateQueries({
        queryKey: ['model-groups', 'models'],
      })
      void queryClient.invalidateQueries({
        queryKey: ['model-groups', 'group-channels'],
      })
    },
    onError: () => toast.error(t('Request failed')),
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Model groups')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          size='sm'
          onClick={() =>
            setForm({ name: '', display_name: '', remark: '', enabled: true })
          }
        >
          <Plus className='mr-1 size-4' />
          {t('New model group')}
        </Button>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <Tabs value={section} onValueChange={setSection}>
          <TabsList>
            <TabsTrigger value='groups'>{t('Model groups')}</TabsTrigger>
            <TabsTrigger value='limits'>{t('Request rate limits')}</TabsTrigger>
            <TabsTrigger value='access'>{t('Group access')}</TabsTrigger>
          </TabsList>

          <TabsContent value='groups' className='space-y-3'>
            <p className='text-muted-foreground text-sm'>
              {t(
                'A user group can use model groups; a model group mounts models and picks the channels that serve them'
              )}
            </p>
            <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-3'>
              {groups.map((group) => {
                const isSelected = group.id === selectedId
                return (
                  <div
                    key={group.id}
                    role='button'
                    tabIndex={0}
                    onClick={() => setSelectedId(group.id)}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter' || event.key === ' ') {
                        setSelectedId(group.id)
                      }
                    }}
                    className={`cursor-pointer rounded-lg border p-4 transition-colors ${
                      isSelected
                        ? 'border-primary bg-primary/5'
                        : 'hover:border-primary/60'
                    }`}
                  >
                    <div className='flex items-start justify-between gap-2'>
                      <div className='min-w-0 space-y-1'>
                        <div className='flex items-center gap-2'>
                          <span className='truncate text-sm font-medium'>
                            {group.name}
                          </span>
                          {isSelected && (
                            <Badge className='bg-primary text-primary-foreground'>
                              {t('Selected')}
                            </Badge>
                          )}
                        </div>
                        {group.display_name && (
                          <div className='text-muted-foreground truncate text-xs'>
                            {group.display_name}
                          </div>
                        )}
                      </div>
                      <div className='flex shrink-0 gap-1'>
                        <Button
                          variant='ghost'
                          size='icon-sm'
                          aria-label={t('Edit')}
                          onClick={(event) => {
                            event.stopPropagation()
                            setForm({
                              id: group.id,
                              name: group.name,
                              display_name: group.display_name,
                              remark: group.remark,
                              enabled: group.enabled,
                            })
                          }}
                        >
                          <Pencil className='size-4' />
                        </Button>
                        <Button
                          variant='ghost'
                          size='icon-sm'
                          aria-label={t('Delete')}
                          onClick={(event) => {
                            event.stopPropagation()
                            setPendingDelete(group)
                          }}
                        >
                          <Trash2 className='size-4' />
                        </Button>
                      </div>
                    </div>
                    <div className='text-muted-foreground mt-3 flex items-center gap-3 text-xs'>
                      <span>
                        {group.model_count} {t('Models')}
                      </span>
                      <Badge variant={group.enabled ? 'secondary' : 'outline'}>
                        {group.enabled ? t('Enabled') : t('Disabled')}
                      </Badge>
                    </div>
                  </div>
                )
              })}
            </div>

            {selected === null ? (
              <p className='text-muted-foreground flex items-center gap-2 text-sm'>
                <Boxes className='size-4' />
                {t(
                  'Select a model group above to mount models and pick channels'
                )}
              </p>
            ) : (
              <div className='space-y-3 rounded-lg border p-4'>
                <div className='text-sm font-medium'>
                  {t('Model group')}: {selected.name}
                </div>
                <Tabs value={tab} onValueChange={setTab}>
                  <TabsList>
                    <TabsTrigger value='models'>
                      {t('Mounted models')}
                    </TabsTrigger>
                    <TabsTrigger value='channels'>
                      {t('Serving channels')}
                    </TabsTrigger>
                  </TabsList>

                  <TabsContent value='models' className='space-y-3'>
                    <p className='text-muted-foreground text-sm'>
                      {t(
                        'One model per line; everyone using this group can call these models'
                      )}
                    </p>
                    <Textarea
                      className='min-h-32 font-mono text-xs'
                      value={modelsText}
                      placeholder={t('One model per line')}
                      onChange={(event) => setModelsText(event.target.value)}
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
                  </TabsContent>

                  <TabsContent value='channels'>
                    <ModelChannels group={selected} />
                  </TabsContent>
                </Tabs>
              </div>
            )}
          </TabsContent>

          <TabsContent value='limits' className='space-y-3'>
            <RateLimits
              groups={groups}
              userGroups={userGroups}
              models={mounted}
            />
          </TabsContent>

          <TabsContent value='access' className='space-y-3'>
            <UserGroupModelGroups groups={groups} userGroups={userGroups} />
          </TabsContent>
        </Tabs>

        <Dialog
          open={form !== null}
          onOpenChange={(open) => !open && setForm(null)}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {form?.id ? t('Edit model group') : t('New model group')}
              </DialogTitle>
            </DialogHeader>
            {form && (
              <div className='space-y-4'>
                <div className='space-y-1.5'>
                  <Label>{t('Name')}</Label>
                  <Input
                    value={form.name}
                    disabled={Boolean(form.id)}
                    onChange={(event) =>
                      setForm({ ...form, name: event.target.value })
                    }
                  />
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Used by channel assignments and rate limits; renaming is disabled'
                    )}
                  </p>
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Display name')}</Label>
                  <Input
                    value={form.display_name}
                    onChange={(event) =>
                      setForm({ ...form, display_name: event.target.value })
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('Remark')}</Label>
                  <Input
                    value={form.remark}
                    onChange={(event) =>
                      setForm({ ...form, remark: event.target.value })
                    }
                  />
                </div>
                <div className='flex items-center gap-2'>
                  <Switch
                    checked={form.enabled}
                    onCheckedChange={(value) =>
                      setForm({ ...form, enabled: Boolean(value) })
                    }
                  />
                  <Label>{t('Enabled')}</Label>
                </div>
              </div>
            )}
            <DialogFooter>
              <Button variant='ghost' onClick={() => setForm(null)}>
                {t('Cancel')}
              </Button>
              <Button
                disabled={saveGroupMutation.isPending}
                onClick={() => form && saveGroupMutation.mutate(form)}
              >
                {t('Save')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <ConfirmDialog
          open={pendingDelete !== null}
          onOpenChange={(open) => !open && setPendingDelete(null)}
          title={t('Delete model group')}
          desc={t('Channels and limits referencing it stop applying')}
          confirmText={t('Delete')}
          destructive
          isLoading={deleteGroupMutation.isPending}
          handleConfirm={() =>
            pendingDelete && deleteGroupMutation.mutate(pendingDelete.id)
          }
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
