// @muw-owned
import { describe, expect, test } from 'vitest'

import {
  useWhaleStore,
  WHALE_DEFAULT_SCALE,
  WHALE_DEFAULT_SOUND_SET,
  WHALE_MAX_SCALE,
  WHALE_MIN_SCALE,
  WHALE_SOUND_FILES,
} from '../whale-store'

/**
 * 小鲸鱼挂件偏好（大小 / 音效开关 / 音效集 / 音量）
 *
 * 边界（0.6–2.0 倍、默认 1.2，2026-09-14 收紧）：滑动条之外还能从 localStorage 手改，
 * setter 一律过一遍夹取，避免脏值把鲸鱼放大到糊屏或缩到看不见。
 * 音效集同理：脏值（或以后删掉的旧集合名）一律回落到默认，不能把 whale 卡成无声。
 */
describe('小鲸鱼挂件偏好', () => {
  test('默认：1.2 倍、音效开、音量满、音效集 = 小黄鸭、挂件可见', () => {
    useWhaleStore.setState({
      visible: true,
      scale: WHALE_DEFAULT_SCALE,
      soundOn: true,
      volume: 1,
      soundSet: WHALE_DEFAULT_SOUND_SET,
    })
    const state = useWhaleStore.getState()
    expect(state.scale).toBe(WHALE_DEFAULT_SCALE)
    expect(state.scale).toBe(1.2)
    expect(state.soundOn).toBe(true)
    expect(state.volume).toBe(1)
    expect(state.soundSet).toBe('duck')
    expect(state.visible).toBe(true)
  })

  test('整个挂件可以关（关了 Whale 整块不渲染，见 whale.tsx 的 early return）', () => {
    useWhaleStore.getState().setVisible(false)
    expect(useWhaleStore.getState().visible).toBe(false)
    useWhaleStore.getState().setVisible(true)
    expect(useWhaleStore.getState().visible).toBe(true)
  })

  test('大小夹在 0.6–2.0，并按 0.1 取整', () => {
    const { setScale } = useWhaleStore.getState()
    setScale(99)
    expect(useWhaleStore.getState().scale).toBe(WHALE_MAX_SCALE)
    setScale(0)
    expect(useWhaleStore.getState().scale).toBe(WHALE_MIN_SCALE)
    setScale(1.23456)
    expect(useWhaleStore.getState().scale).toBe(1.2)
    setScale(Number.NaN)
    expect(useWhaleStore.getState().scale).toBe(WHALE_DEFAULT_SCALE)
  })

  test('音量夹在 0–1（保留两位）', () => {
    const { setVolume } = useWhaleStore.getState()
    setVolume(3)
    expect(useWhaleStore.getState().volume).toBe(1)
    setVolume(-1)
    expect(useWhaleStore.getState().volume).toBe(0)
    setVolume(0.4567)
    expect(useWhaleStore.getState().volume).toBe(0.46)
  })

  test('音效开关可关（关了就不出声，见 whale.tsx 的音效门）', () => {
    useWhaleStore.getState().setSoundOn(false)
    expect(useWhaleStore.getState().soundOn).toBe(false)
    useWhaleStore.getState().setSoundOn(true)
    expect(useWhaleStore.getState().soundOn).toBe(true)
  })

  test('音效集可切（小黄鸭 ⇄ 音效 1），脏值回落默认', () => {
    const { setSoundSet } = useWhaleStore.getState()
    setSoundSet('fx1')
    expect(useWhaleStore.getState().soundSet).toBe('fx1')
    setSoundSet('duck')
    expect(useWhaleStore.getState().soundSet).toBe('duck')
    // localStorage 被手改 / 以后删掉集合名时不能把鲸鱼卡成无声
    setSoundSet('fx2' as never)
    expect(useWhaleStore.getState().soundSet).toBe(WHALE_DEFAULT_SOUND_SET)
  })

  test('两套素材各自成套，路径互不相同', () => {
    const { duck, fx1 } = WHALE_SOUND_FILES
    expect(duck.press).toBe('/whale/duck-press.mp3')
    expect(duck.release).toBe('/whale/duck-release.mp3')
    expect(fx1.press).toBe('/whale/fx1-press.mp3')
    expect(fx1.release).toBe('/whale/fx1-release.mp3')
    // 按压与松手不能是同一个文件（同文件会互相抢断，原版专门为此加了 100ms 重叠逻辑）
    for (const set of [duck, fx1]) expect(set.press).not.toBe(set.release)
  })
})
