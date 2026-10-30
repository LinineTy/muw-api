// @muw-owned
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ModelGuardSection } from '../model-guard-section'

const emptyPayload = {
  success: true,
  message: '',
  data: { rules: [], status: [], models: ['GLM-5.3'] },
}

describe('ModelGuardSection', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    vi.spyOn(api, 'get').mockResolvedValue({ data: emptyPayload } as never)
  })

  it('builds the rule form from project controls, not native ones', async () => {
    render(<ModelGuardSection />)
    await waitFor(() =>
      expect(api.get).toHaveBeenCalledWith('/api/option/model_guard')
    )

    await userEvent.click(
      screen.getByRole('button', { name: /New rule|新建规则/ })
    )
    const dialog = await screen.findByRole('dialog')

    // 原生 <select> 与 <input type="time"> 会拉起系统控件，破坏主题一致性
    expect(dialog.querySelector('select')).toBeNull()
    expect(dialog.querySelector('input[type="time"]')).toBeNull()
    // 触发条件 / 起 / 止 三处都应是项目自己的 Select
    expect(
      dialog.querySelectorAll('[data-slot="select-trigger"]').length
    ).toBeGreaterThanOrEqual(3)
  })
})
