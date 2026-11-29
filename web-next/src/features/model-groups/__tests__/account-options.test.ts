// @muw-owned
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { listAccountOptions, listChannelOptions } from '../api'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))

vi.mock('@/lib/http-client', () => ({ api: { get } }))

const page = (items: unknown[], total: number) => ({
  data: { data: { items, total } },
})

describe('rate limit option loaders', () => {
  beforeEach(() => {
    get.mockReset()
  })

  it('unwraps the account wrapper instead of reading id/name off the row', async () => {
    get.mockResolvedValueOnce(
      page([{ account: { id: 7, name: 'acct-7' }, channel_count: 2 }], 1)
    )

    await expect(listAccountOptions()).resolves.toEqual([
      { id: 7, name: 'acct-7' },
    ])
    expect(get).toHaveBeenCalledWith('/api/account/', {
      params: { p: 1, page_size: 100 },
    })
  })

  it('pages through accounts until total is reached', async () => {
    get
      .mockResolvedValueOnce(page([{ account: { id: 1, name: 'a' } }], 2))
      .mockResolvedValueOnce(page([{ account: { id: 2, name: 'b' } }], 2))

    await expect(listAccountOptions()).resolves.toEqual([
      { id: 1, name: 'a' },
      { id: 2, name: 'b' },
    ])
    expect(get).toHaveBeenCalledTimes(2)
    expect(get).toHaveBeenLastCalledWith('/api/account/', {
      params: { p: 2, page_size: 100 },
    })
  })

  it('pages through channels and splits the model list', async () => {
    get
      .mockResolvedValueOnce(
        page([{ id: 3, name: 'openai-a', models: 'gpt-4o, gpt-4o-mini' }], 2)
      )
      .mockResolvedValueOnce(page([{ id: 4, name: 'openai-b' }], 2))

    await expect(listChannelOptions()).resolves.toEqual([
      { id: 3, name: 'openai-a', models: ['gpt-4o', 'gpt-4o-mini'] },
      { id: 4, name: 'openai-b', models: [] },
    ])
    expect(get).toHaveBeenCalledTimes(2)
    expect(get).toHaveBeenLastCalledWith('/api/channel/', {
      params: { p: 2, page_size: 100 },
    })
  })
})
