// @muw-owned
import { createContext, useContext } from 'react'

/**
 * 窗口内「紧凑（手机视图）」的**容器**断点。
 *
 * ⚠️ 比壳自己的手机断点（768）小得多：一个窗口本来就比屏幕小，断点取大值会让
 * PC 上一开窗就直接落进手机视图；取小值才符合"缩到很窄才切"的直觉。
 */
export const CONTENT_COMPACT_WIDTH = 480

export const ContentCompactContext = createContext(false)

/** 当前实例内容容器是否处于紧凑态（窗口被拉窄 / 手机上）。 */
export function useContentCompact(): boolean {
  return useContext(ContentCompactContext)
}
