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
import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { assert, expect, test } from 'vitest'

import { GroupRatioVisualEditor } from '../group-ratio-visual-editor'

function PricingFixture() {
  const [settings, setSettings] = useState<Record<string, string>>({
    GroupRatio: '{"default":1}',
    TopupGroupRatio: '{}',
    UserUsableGroups: '{}',
    GroupDescriptions: '{}',
  })
  return (
    <>
      <GroupRatioVisualEditor
        section='pricing'
        onSectionChange={() => {}}
        defaultUseAutoGroupField={null}
        groupRatio={settings.GroupRatio}
        topupGroupRatio={settings.TopupGroupRatio}
        userUsableGroups={settings.UserUsableGroups}
        groupDescriptions={settings.GroupDescriptions}
        groupGroupRatio='{}'
        autoGroups='[]'
        maxTokenAutoGroupsField={null}
        groupSpecialUsableGroup='{}'
        onChange={(field, value) =>
          setSettings((current) => ({ ...current, [field]: value }))
        }
      />
      <output aria-label='Saved ratios'>{JSON.stringify(settings)}</output>
    </>
  )
}

test.each([
  ['GroupRatio', 0],
  ['TopupGroupRatio', 1],
] as const)(
  '%s preserves typed decimals and accepts them as valid numeric ratios',
  async (key, index) => {
    const user = userEvent.setup()
    render(<PricingFixture />)
    // 每次编辑后表格行会被重渲染，元素引用会失效，故按需重新查询
    const spinbutton = () => {
      const row = screen.getByDisplayValue('default').closest('tr')
      assert(row)
      // 按 aria-label 精确定位（该行有两个数值框，索引写法在有隐藏表格时会错位）
      return within(row).getByRole('spinbutton', {
        name: index === 0 ? 'Ratio' : 'Top-up ratio',
      }) as HTMLInputElement
    }
    fireEvent.change(spinbutton(), { target: { value: '0.0' } })
    expect(spinbutton().value).toBe('0.0')
    await user.clear(spinbutton())
    await user.type(spinbutton(), '0.04')
    expect(spinbutton()).toHaveValue(0.04)
    await user.tab()
    expect(spinbutton().checkValidity()).toBe(true)
    const saved = JSON.parse(
      screen.getByRole('status', { name: 'Saved ratios' }).textContent ?? '{}'
    )
    expect(JSON.parse(saved[key])).toEqual({ default: 0.04 })
    await user.clear(spinbutton())
    await user.type(spinbutton(), '0.0001')
    expect(spinbutton()).toHaveValue(0.0001)
    expect(spinbutton().checkValidity()).toBe(true)
    await user.clear(spinbutton())
    await user.type(spinbutton(), '0.00001')
    expect(spinbutton().validity.stepMismatch).toBe(true)
    await user.clear(spinbutton())
    await user.type(spinbutton(), '-0.04')
    expect(spinbutton().validity.rangeUnderflow).toBe(true)
  }
)
