// @muw-owned

import { beforeEach, describe, expect, test } from 'vitest'

import { useDesktopIconsStore } from '../desktop-icons'

describe('desktop icons order', () => {
  beforeEach(() => {
    useDesktopIconsStore.setState({ ids: ['chat', 'wallet', 'keys'] })
  })

  test('move() 把图标挪到目标下标，其余保持相对顺序', () => {
    useDesktopIconsStore.getState().move('keys', 0)
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'keys',
      'chat',
      'wallet',
    ])

    useDesktopIconsStore.getState().move('keys', 2)
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'chat',
      'wallet',
      'keys',
    ])
  })

  test('move() 对不存在的 id 与越界下标都安全', () => {
    useDesktopIconsStore.getState().move('missing', 1)
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'chat',
      'wallet',
      'keys',
    ])

    useDesktopIconsStore.getState().move('chat', 99)
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'wallet',
      'keys',
      'chat',
    ])
  })

  test('add() 不重复、remove() 只删这一项', () => {
    const store = useDesktopIconsStore.getState()
    store.add('chat')
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'chat',
      'wallet',
      'keys',
    ])
    store.add('usage-logs')
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'chat',
      'wallet',
      'keys',
      'usage-logs',
    ])
    store.remove('wallet')
    expect(useDesktopIconsStore.getState().ids).toEqual([
      'chat',
      'keys',
      'usage-logs',
    ])
  })
})
