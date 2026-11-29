// @muw-owned
import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { Message } from '../types'
import { usePlaygroundState } from './use-playground-state'

const syncMocks = vi.hoisted(() => ({
  push: vi.fn(async (_conversation: unknown) => {}),
  pull: vi.fn(async () => null),
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))

vi.mock('../lib/sync/conversation-sync', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('../lib/sync/conversation-sync')>()
  return {
    ...actual,
    pullServerConversations: () => syncMocks.pull(),
    pushServerConversation: (conversation: unknown) =>
      syncMocks.push(conversation),
  }
})

function userMessage(content: string): Message {
  return {
    key: 'user-1',
    from: 'user',
    versions: [{ id: 'user-1-v1', content }],
  }
}

function assistantMessage(content: string): Message {
  return {
    key: 'assistant-1',
    from: 'assistant',
    versions: [{ id: 'assistant-1-v1', content }],
    status: 'streaming',
  }
}

async function waitForSettle() {
  // 比 CONVERSATIONS_SAVE_DEBOUNCE_MS(500ms) 多留一点余量，任何被调度
  // 的服务端推送都会在这段时间内落地。
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 700))
  })
}

describe('usePlaygroundState 服务端同步节奏', () => {
  beforeEach(() => {
    localStorage.clear()
    syncMocks.push.mockClear()
    syncMocks.pull.mockClear()
  })

  it('流式期间只写本地缓存，一轮结束后才推送一次', async () => {
    const { result } = renderHook(() => usePlaygroundState())
    await waitFor(() => expect(result.current.isLoadingMessages).toBe(false))

    act(() => {
      result.current.updateMessages([userMessage('你好'), assistantMessage('')])
    })

    // 模拟流式：每 50ms 追加一次内容，共 10 次。
    for (let index = 1; index <= 10; index += 1) {
      act(() => {
        result.current.updateMessages((previous) =>
          previous.map((message) =>
            message.key === 'assistant-1'
              ? {
                  ...message,
                  versions: [
                    { id: 'assistant-1-v1', content: 'x'.repeat(index) },
                  ],
                }
              : message
          )
        )
      })
    }

    await waitForSettle()
    expect(syncMocks.push).not.toHaveBeenCalled()

    act(() => {
      result.current.syncActiveConversation()
    })

    await waitFor(() => expect(syncMocks.push).toHaveBeenCalledTimes(1))
    const pushed = syncMocks.push.mock.calls[0][0] as {
      messages: Message[]
    }
    expect(pushed.messages[1].versions[0].content).toHaveLength(10)
  })

  it('离散操作（删消息）立即推送一次', async () => {
    const { result } = renderHook(() => usePlaygroundState())
    await waitFor(() => expect(result.current.isLoadingMessages).toBe(false))

    act(() => {
      result.current.updateMessages([
        userMessage('第一句'),
        userMessage('第二句'),
      ])
    })
    await waitForSettle()
    expect(syncMocks.push).not.toHaveBeenCalled()

    act(() => {
      result.current.updateMessages((previous) => previous.slice(0, 1), true)
    })

    await waitFor(() => expect(syncMocks.push).toHaveBeenCalledTimes(1))
    const pushed = syncMocks.push.mock.calls[0][0] as {
      messages: Message[]
    }
    expect(pushed.messages).toHaveLength(1)
  })
})
