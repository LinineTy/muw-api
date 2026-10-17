// @muw-owned
import { useMutation } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

import { updateProxy } from '../api'
import {
  appendProbeSource,
  COMMON_PROBE_SOURCES,
  PROBE_METHOD_OPTIONS,
} from '../probe'
import type { ProxyListItem } from '../types'

type ProbeSettingsDialogProps = {
  proxy: ProxyListItem | null
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}

/** 一条出口的探测设置：探测方式 + 探测源（留空 = 按绑定的账户/渠道自动解析）。 */
export function ProbeSettingsDialog(props: ProbeSettingsDialogProps) {
  const { t } = useTranslation()
  const [method, setMethod] = useState('both')
  const [targets, setTargets] = useState('')

  useEffect(() => {
    if (props.proxy) {
      setMethod(props.proxy.probe_method || 'both')
      setTargets(props.proxy.probe_sources ?? '')
    }
  }, [props.proxy])

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!props.proxy) return
      await updateProxy(props.proxy.id, {
        probe_method: method,
        probe_sources: targets,
      })
    },
    onSuccess: () => {
      toast.success(t('Saved'))
      props.onOpenChange(false)
      props.onSaved()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  return (
    <Dialog
      open={props.proxy != null}
      onOpenChange={props.onOpenChange}
      title={t('Probe settings')}
      description={t('Probes run once per exit for every account bound to it.')}
      contentClassName='sm:max-w-lg'
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button
            onClick={() => saveMutation.mutate()}
            disabled={saveMutation.isPending}
          >
            {t('Save')}
          </Button>
        </>
      }
    >
      <div className='space-y-1.5'>
        <Label>{t('Probe method')}</Label>
        <Select
          items={PROBE_METHOD_OPTIONS.map((option) => ({
            value: option.value,
            label: t(option.label),
          }))}
          value={method}
          onValueChange={(value) => setMethod(String(value))}
        >
          <SelectTrigger className='h-9'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {PROBE_METHOD_OPTIONS.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {t(option.label)}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>

      <div className='space-y-1.5'>
        <Label>{t('Probe sources')}</Label>
        <Textarea
          value={targets}
          onChange={(e) => setTargets(e.target.value)}
          rows={3}
          placeholder='https://opencode.ai/inference'
        />
        <p className='text-muted-foreground text-xs'>
          {t(
            'One URL per line. Leave empty to resolve from the bound accounts.'
          )}
        </p>
      </div>

      <div className='flex flex-wrap items-center gap-1.5'>
        <span className='text-muted-foreground text-xs'>
          {t('Common sources')}
        </span>
        {COMMON_PROBE_SOURCES.map((target) => (
          <Button
            key={target}
            type='button'
            variant='outline'
            size='sm'
            onClick={() =>
              setTargets((prev) => appendProbeSource(prev, target))
            }
          >
            {target.replace(/^https?:\/\//, '').replace(/\/.*$/, '')}
          </Button>
        ))}
      </div>
    </Dialog>
  )
}
