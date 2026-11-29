// @muw-owned
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { ModelCard } from '../components/model-card'
import type { PricingModel } from '../types'

vi.mock('@/lib/lobe-icon', () => ({ getLobeIcon: () => null }))

afterEach(() => cleanup())

const model: PricingModel = {
  id: 1,
  model_name: 'ratio-model',
  quota_type: 0,
  model_ratio: 2.5,
  completion_ratio: 8,
  cache_ratio: 0.25,
  enable_groups: ['base', 'premium'],
  group_ratio: { base: 1, premium: 1.5 },
}

function renderCard(selectedGroup?: string) {
  return render(
    <ModelCard
      model={model}
      selectedGroup={selectedGroup}
      tokenUnit='M'
      onClick={() => undefined}
    />
  )
}

test('shows base list prices when no group is selected', () => {
  renderCard('all')

  // 输出 2.5 × 2 × 8 = 40，输入 5，缓存读 1.25，均不含分组倍率
  expect(screen.getByText('$40')).toBeInTheDocument()
  expect(screen.getByText('$5')).toBeInTheDocument()
  expect(screen.queryByText('$60')).not.toBeInTheDocument()
})

test('applies the selected group ratio to every price', () => {
  renderCard('premium')

  // 「premium」倍率 1.5 ⇒ 输出 60、输入 7.5、缓存读 1.875
  expect(screen.getByText('$60')).toBeInTheDocument()
  expect(screen.queryByText('$40')).not.toBeInTheDocument()
})
