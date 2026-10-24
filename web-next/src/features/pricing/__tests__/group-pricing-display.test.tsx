import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ModelDetailsContent } from '../components/model-details'
import type { PricingModel } from '../types'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))

const baseModel: PricingModel = {
  id: 7,
  model_name: 'gpt-test',
  quota_type: 0,
  model_ratio: 2.5,
  completion_ratio: 8,
  image_ratio: 2,
  enable_groups: ['22222', 'default'],
}

const clients: QueryClient[] = []

function renderDetails(
  model: PricingModel,
  groupRatio: Record<string, number>
) {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { data: { groups: [] } } })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <ModelDetailsContent
        model={model}
        groupRatio={groupRatio}
        usableGroup={Object.fromEntries(
          Object.entries(groupRatio).map(([group, ratio]) => [
            group,
            { desc: '', ratio },
          ])
        )}
        endpointMap={{}}
        autoGroups={[]}
        priceRate={1}
        usdExchangeRate={1}
        tokenUnit='M'
      />
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  clients.forEach((client) => client.clear())
  clients.length = 0
  vi.restoreAllMocks()
})

it('states that every group shares the base price instead of repeating a table', () => {
  renderDetails(baseModel, { '22222': 1, default: 1 })

  expect(
    screen.queryByRole('columnheader', { name: 'Group' })
  ).not.toBeInTheDocument()
  expect(screen.getByText('Same as the base price above')).toBeVisible()
  expect(screen.getByText('22222')).toBeVisible()
})

it('folds the multiplier into the group column when groups differ', () => {
  renderDetails({ ...baseModel, enable_groups: ['default', 'vip'] }, {
    default: 1,
    vip: 1.5,
  })

  expect(screen.getByRole('columnheader', { name: 'Group' })).toBeVisible()
  expect(
    screen.queryByRole('columnheader', { name: 'Ratio' })
  ).not.toBeInTheDocument()
  expect(screen.getByText('1.5x')).toBeVisible()
})

it('prints one price line when every group shares a non-base ratio', () => {
  renderDetails(baseModel, { '22222': 1.5, default: 1.5 })

  expect(
    screen.queryByRole('columnheader', { name: 'Group' })
  ).not.toBeInTheDocument()
  expect(screen.getByText('1.5x')).toBeVisible()
  const line = screen.getByText(/Input \$7\.5/)
  expect(line).toBeVisible()
  expect(line.textContent).toContain('Output $60')
  expect(line.textContent).toContain('Image $15')
})
