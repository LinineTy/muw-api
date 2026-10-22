// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { getModelHealthOverview } from '../../api'
import type { ModelHealthOverview } from '../../types'
import { ModelOverview } from '../model-overview'

vi.mock('../../api', () => ({
  getModelHealthOverview: vi.fn(),
}))

const overview: ModelHealthOverview = {
  model_name: 'gpt-x',
  request_count: 312,
  success_count: 310,
  user_traffic_count: 310,
  test_count: 2,
  success_rate: 99.4,
  client_error_count: 2,
  upstream_error_count: 0,
  moderation_count: 0,
  latency_p50: 2100,
  latency_p95: 18000,
  latency_samples: 310,
  ttft_p50: 900,
  ttft_samples: 280,
  tps: 42.3,
  tps_samples: 280,
  series: [
    {
      start: 1_700_000_000,
      request_count: 10,
      success_rate: 100,
      latency_p50: 1000,
      latency_p95: 2000,
      latency_samples: 10,
      ttft_p50: 500,
      ttft_samples: 8,
      tps: 40,
      tps_samples: 8,
    },
    {
      start: 1_700_003_600,
      request_count: 0,
      success_rate: 0,
      latency_p50: 0,
      latency_p95: 0,
      latency_samples: 0,
      ttft_p50: 0,
      ttft_samples: 0,
      tps: 0,
      tps_samples: 0,
    },
  ],
}

function renderOverview() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  )
  return render(<ModelOverview modelName='gpt-x' days={1} isAdmin />, { wrapper })
}

describe('ModelOverview', () => {
  it('样本够时给出成功率、延迟分位、首字与吞吐', async () => {
    vi.mocked(getModelHealthOverview).mockResolvedValue({
      success: true,
      data: overview,
    })

    renderOverview()

    expect(await screen.findByText('99.4%')).toBeInTheDocument()
    // 卡片主数字只放 p50；p95 挪到折线里，不再和 p50 挤一行
    expect(screen.getByText('2.1s')).toBeInTheDocument()
    expect(screen.queryByText(/p95 18s/)).toBeNull()
    expect(screen.getByText('900ms')).toBeInTheDocument()
    expect(screen.getByText('42.3 t/s')).toBeInTheDocument()
    expect(screen.getByText('n=312')).toBeInTheDocument()
    // 流式专有的两项都标注了「仅流式」
    expect(screen.getAllByText(/Streaming only|仅流式/)).toHaveLength(2)
  })

  it('样本不足时不显示数字，只说明缺多少', async () => {
    vi.mocked(getModelHealthOverview).mockResolvedValue({
      success: true,
      data: {
        ...overview,
        request_count: 4,
        latency_samples: 4,
        ttft_samples: 0,
        tps_samples: 0,
      },
    })

    renderOverview()

    expect(
      await screen.findAllByText(/Not enough samples \(n=4\)|样本不足（n=4）/)
    ).toHaveLength(4)
    expect(screen.queryByText('99.4%')).toBeNull()
  })
})
