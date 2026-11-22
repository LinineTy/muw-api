// @muw-owned
import type { TFunction } from 'i18next'
import { describe, expect, it } from 'vitest'

import { scopeCatalogLabels, scopeLabel, scopeTextList } from '../scopes'

const t = ((key: string) => key) as unknown as TFunction

const labels = scopeCatalogLabels([
  {
    resource: 'model',
    label_key: 'Models',
    actions: [
      {
        action: 'read',
        label_key: 'View',
        description_key: 'View models and vendors',
      },
      {
        action: 'write',
        label_key: 'Edit',
        description_key: 'Edit models and vendors',
      },
    ],
  },
])

describe('scopeLabel', () => {
  it('uses the scope dictionary for resource and action names', () => {
    expect(scopeLabel('model:read', t, labels)).toBe('Models · View')
    expect(scopeLabel('model:write', t, labels)).toBe('Models · Edit')
  })

  it('falls back to the raw scope until the dictionary arrives', () => {
    expect(scopeLabel('model:read', t)).toBe('model:read')
  })

  it('does not treat a scope with extra colons as a resource action', () => {
    expect(scopeLabel('model:read:extra', t, labels)).toBe('model:read:extra')
  })

  it('keeps standard OIDC scopes readable without the dictionary', () => {
    expect(scopeLabel('profile', t)).toBe(
      'Read your username, display name and avatar'
    )
    expect(scopeTextList(['openid', 'model:read'], t, labels)).toEqual([
      'Confirm that you are signed in to this site',
      'Models · View',
    ])
  })
})
