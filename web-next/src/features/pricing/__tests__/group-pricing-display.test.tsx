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

function renderDetailsText(groupRatio: Record<string, number>) {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { data: { groups: [] } } })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  const { container } = render(
    <QueryClientProvider client={client}>
      <ModelDetailsContent
        model={baseModel}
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
  return container.textContent ?? ''
}

afterEach(() => {
  cleanup()
  clients.forEach((client) => client.clear())
  clients.length = 0
  vi.restoreAllMocks()
})
it('renders no group-pricing section at all', () => {
  renderDetails(baseModel, { '22222': 1, default: 1 })

  expect(screen.queryByText('Pricing by Group')).not.toBeInTheDocument()
  expect(screen.queryByText('Auto Group Chain')).not.toBeInTheDocument()
  expect(
    screen.queryByText('Same as the base price above')
  ).not.toBeInTheDocument()
  expect(screen.queryByText('22222')).not.toBeInTheDocument()
})

it('keeps the base price when a group carries a different ratio', () => {
  // 同一张模型，倍率 1 与倍率 1.5 渲染出来必须一字不差：抽屉只展示基准价。
  const flat = renderDetailsText({ '22222': 1, default: 1 })
  const scaled = renderDetailsText({ '22222': 1.5, default: 1.5 })

  expect(scaled).toBe(flat)
  expect(scaled).not.toContain('1.5x')
  expect(scaled).not.toContain('$7.5')
})
