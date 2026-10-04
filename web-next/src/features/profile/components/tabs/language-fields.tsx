// @muw-owned
/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Loader2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Combobox } from '@/components/ui/combobox'
import {
  INTERFACE_LANGUAGE_OPTIONS,
  normalizeInterfaceLanguage,
} from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { updateUserLanguage } from '../../api'
import { parseUserSettings } from '../../lib'
import type { UserProfile } from '../../types'

type LanguageFieldsProps = {
  profile: UserProfile | null
  onProfileUpdate: () => void
}

/**
 * 界面语言（「设置」卡的语言页签）。
 *
 * 与其他页签不同，这里**改完即存**（走 `updateUserLanguage`，独立接口），
 * 不参与卡片底部那个保存按钮。
 */
export function LanguageFields(props: LanguageFieldsProps) {
  const { t, i18n } = useTranslation()
  const { auth } = useAuthStore()
  const [saving, setSaving] = useState(false)

  const savedLanguage = useMemo(() => {
    const settings = parseUserSettings(props.profile?.setting)
    return normalizeInterfaceLanguage(settings.language || i18n.language)
  }, [props.profile?.setting, i18n.language])

  const [currentLanguage, setCurrentLanguage] = useState(savedLanguage)

  useEffect(() => {
    setCurrentLanguage(savedLanguage)
  }, [savedLanguage])

  const handleLanguageChange = async (language: string | null) => {
    if (!language) return
    const nextLanguage = normalizeInterfaceLanguage(language)
    if (nextLanguage === currentLanguage) return

    const previousLanguage = currentLanguage
    setCurrentLanguage(nextLanguage)
    setSaving(true)
    await i18n.changeLanguage(nextLanguage)

    try {
      const response = await updateUserLanguage(nextLanguage)
      if (!response.success) {
        throw createServerError(response, t('Failed to update settings'))
      }

      if (auth.user) {
        const existingSetting =
          typeof auth.user.setting === 'string'
            ? parseUserSettings(auth.user.setting)
            : (auth.user.setting ?? {})
        auth.setUser({
          ...auth.user,
          setting: JSON.stringify({
            ...existingSetting,
            language: nextLanguage,
          }),
        })
      }

      props.onProfileUpdate()
      toast.success(t('Language preference saved'))
    } catch (error) {
      setCurrentLanguage(previousLanguage)
      await i18n.changeLanguage(previousLanguage)
      handleServerError(error, t('Failed to update settings'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className='flex flex-col gap-3 @2xl/content:flex-row @2xl/content:items-center @2xl/content:justify-between @2xl/content:gap-4'>
      <div className='space-y-1'>
        <div className='text-sm font-medium'>{t('Interface Language')}</div>
        <p className='text-muted-foreground line-clamp-2 text-xs @2xl/content:text-sm'>
          {t(
            'Language preferences sync across your signed-in devices and affect API error messages.'
          )}
        </p>
      </div>
      <div className='flex items-center gap-2 @2xl/content:min-w-48'>
        <Combobox
          options={INTERFACE_LANGUAGE_OPTIONS.map((language) => ({
            value: language.code,
            label: language.label,
          }))}
          value={currentLanguage}
          onValueChange={handleLanguageChange}
          disabled={saving}
          className='w-full @2xl/content:w-48'
          placeholder={t('Select language')}
        />
        {saving && (
          <Loader2 className='text-muted-foreground size-4 animate-spin' />
        )}
      </div>
    </div>
  )
}
