// @muw-owned
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { ModelHealthRow } from '../../types'
import { ModelHealthCard } from '../model-health-card'

function row(over: Partial<ModelHealthRow> = {}): ModelHealthRow {
  return {
    channel_id: 1,
    channel_name: 'OpenAI',
    model_name: 'gpt-x',
    test_count: 4,
    success_count: 1,
    success_rate: 25,
    avg_response_time: 120,
    last_response_time: 120,
    last_test_time: 1789890000,
    last_error: '',
    upstream_error_count: 2,
    client_error_count: 1,
    moderation_count: 0,
    trend: [
      {
        start: 1789890000,
        test_count: 4,
        success_count: 1,
        client_error_count: 1,
        upstream_error_count: 2,
        moderation_count: 0,
        avg_response_time: 120,
      },
    ],
    ...over,
  }
}

// ChannelBlock 里用了 useQuery（展开时才真正发请求），渲染链路必须带 Provider
function renderCard(node: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>
  )
}

describe('ModelHealthCard', () => {
  it('卡片只放结论：模型名 + 渠道入口 + 成功率 + 错误分类', () => {
    renderCard(<ModelHealthCard modelName='gpt-x' rows={[row()]} days={1} />)

    expect(screen.getByText('gpt-x')).toBeInTheDocument()
    // 「N 个渠道 ›」入口
    expect(screen.getByText(/1 channels|1 个渠道/)).toBeInTheDocument()
    // 成功率（技术口径：(1+0)/(4-1)=33.3%）
    expect(screen.getByText('33.3%')).toBeInTheDocument()
    // 分类标签：上游 2 / 请求侧 1，审核 0 不出现
    expect(screen.getByText(/×2/)).toBeInTheDocument()
    expect(screen.getByText(/×1/)).toBeInTheDocument()
    expect(screen.queryByText(/Content moderation|内容审核/)).toBeNull()
  })

  it('点卡片打开渠道弹窗（弹窗里是渠道明细）', async () => {
    renderCard(<ModelHealthCard modelName='gpt-x' rows={[row()]} days={1} />)

    expect(screen.queryByText('OpenAI')).toBeNull()
    await userEvent.click(screen.getByText('gpt-x'))
    expect(await screen.findByText('OpenAI')).toBeInTheDocument()
  })
})
