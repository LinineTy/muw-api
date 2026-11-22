// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Textarea } from '@/components/ui/textarea'
import { getAccessTokenCatalog } from '@/features/security/api'
import { accessTokenQueryKeys } from '@/features/security/lib/query-keys'
import { useAuthStore } from '@/stores/auth-store'

import { submitApplication } from '../api'
import { OAUTH_QUERY_KEY } from '../constants'
import { SCOPE_LABELS, SUPPORTED_SCOPES } from '../scopes'

const CLIENT_TYPE_OPTIONS = [
  {
    value: 'public',
    label: 'Public client (no secret, uses PKCE)',
  },
  {
    value: 'confidential',
    label: 'Confidential client (server side, with a secret)',
  },
] as const

export function ApplyApplicationDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [redirectUris, setRedirectUris] = useState('')
  const [scopes, setScopes] = useState<string[]>(['openid', 'profile'])
  const [apiScopes, setApiScopes] = useState<string[]>([])
  const [clientType, setClientType] = useState('public')
  const [reason, setReason] = useState('')

  const { data: scopeCatalog } = useQuery({
    queryKey: accessTokenQueryKeys.catalog(userId),
    queryFn: getAccessTokenCatalog,
    enabled: props.open,
    staleTime: 5 * 60 * 1000,
  })

  const mutation = useMutation({
    mutationFn: submitApplication,
    onSuccess: async () => {
      toast.success(t('Application submitted, waiting for review'))
      setName('')
      setDescription('')
      setRedirectUris('')
      setScopes(['openid', 'profile'])
      setApiScopes([])
      setClientType('public')
      setReason('')
      props.onOpenChange(false)
      await queryClient.invalidateQueries({ queryKey: OAUTH_QUERY_KEY })
    },
  })

  const submit = () => {
    mutation.mutate({
      name,
      description,
      redirect_uris: redirectUris
        .split('\n')
        .map((line) => line.trim())
        .filter(Boolean),
      scopes: Array.from(new Set([...scopes, ...apiScopes])),
      client_type: clientType,
      apply_reason: reason,
    })
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Apply for a new application')}
      description={t(
        'Applications stay unusable until an administrator approves them.'
      )}
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={mutation.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button
            onClick={submit}
            disabled={mutation.isPending || !name || !redirectUris}
          >
            {t('Submit application')}
          </Button>
        </>
      }
    >
      <div className='flex flex-col gap-3'>
        <div className='flex flex-col gap-1.5'>
          <Label htmlFor='oauth-apply-name'>{t('Application name')}</Label>
          <Input
            id='oauth-apply-name'
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </div>
        <div className='flex flex-col gap-1.5'>
          <Label htmlFor='oauth-apply-description'>{t('Description')}</Label>
          <Input
            id='oauth-apply-description'
            value={description}
            onChange={(event) => setDescription(event.target.value)}
          />
        </div>
        <div className='flex flex-col gap-1.5'>
          <Label htmlFor='oauth-apply-redirects'>
            {t('Redirect URIs, one per line')}
          </Label>
          <Textarea
            id='oauth-apply-redirects'
            rows={3}
            placeholder='https://app.example.com/callback'
            value={redirectUris}
            onChange={(event) => setRedirectUris(event.target.value)}
          />
        </div>
        <div className='flex flex-col gap-2'>
          <Label>{t('Application type')}</Label>
          <RadioGroup
            value={clientType}
            onValueChange={(value) => setClientType(value as string)}
            className='gap-2'
          >
            {CLIENT_TYPE_OPTIONS.map((option) => (
              <Label
                key={option.value}
                htmlFor={`oauth-client-type-${option.value}`}
                className='flex items-center gap-2 text-sm font-normal'
              >
                <RadioGroupItem
                  id={`oauth-client-type-${option.value}`}
                  value={option.value}
                />
                {t(option.label)}
              </Label>
            ))}
          </RadioGroup>
        </div>
        <div className='flex flex-col gap-2'>
          <Label>{t('Requested scopes')}</Label>
          {SUPPORTED_SCOPES.map((scope) => (
            <Label
              key={scope}
              htmlFor={`oauth-apply-scope-${scope}`}
              className='flex items-center gap-2 text-sm font-normal'
            >
              <Checkbox
                id={`oauth-apply-scope-${scope}`}
                checked={scopes.includes(scope)}
                disabled={scope === 'openid'}
                onCheckedChange={(checked) =>
                  setScopes((current) =>
                    checked === true
                      ? Array.from(new Set([...current, scope]))
                      : current.filter((item) => item !== scope)
                  )
                }
              />
              {t(SCOPE_LABELS[scope])}
            </Label>
          ))}
        </div>
        <div className='flex flex-col gap-2'>
          <Label>{t('API permissions (optional)')}</Label>
          <p className='text-muted-foreground text-xs'>
            {t(
              'The app receives a permanent access token with these permissions once the user approves.'
            )}
          </p>
          <div className='max-h-40 space-y-1 overflow-y-auto rounded-md border p-2'>
            {scopeCatalog
              ? scopeCatalog.groups.flatMap((group) =>
                  group.resources.flatMap((resource) =>
                    resource.actions.map((action) => {
                      const value = `${resource.resource}:${action.action}`
                      return (
                        <Label
                          key={value}
                          className='flex items-center gap-2 text-sm font-normal'
                        >
                          <Checkbox
                            checked={apiScopes.includes(value)}
                            onCheckedChange={(checked) =>
                              setApiScopes((current) =>
                                checked === true
                                  ? Array.from(new Set([...current, value]))
                                  : current.filter((item) => item !== value)
                              )
                            }
                          />
                          {t(resource.label_key)} · {t(action.label_key)}
                        </Label>
                      )
                    })
                  )
                )
              : null}
          </div>
        </div>
        <div className='flex flex-col gap-1.5'>
          <Label htmlFor='oauth-apply-reason'>
            {t('Reason for the request')}
          </Label>
          <Textarea
            id='oauth-apply-reason'
            rows={2}
            value={reason}
            onChange={(event) => setReason(event.target.value)}
          />
        </div>
      </div>
    </Dialog>
  )
}
