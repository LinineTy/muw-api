// @muw-owned

/**
 * 新窗口的级联落位。
 *
 * 在「居中 + 允许偏移的范围」里按视口大小算出尽可能多的落位，依次取用 ——
 * 位置用尽才回头重来（早期实现写死 `index % 6`，第七个窗口就必然压在第一个上）。
 */

const STEP = 26
/** 偏移范围上限：不让窗口一路溜到屏幕边缘，够看清错位就行 */
const ROOM_X_CAP = 260
const ROOM_Y_CAP = 180

export type CascadeOffset = {
  dx: number
  dy: number
  /** 落位总数（视口越小越少，至少 1） */
  slots: number
}

export function cascadeOffset(
  index: number,
  vw: number,
  vh: number,
  w: number,
  h: number
): CascadeOffset {
  const roomX = Math.max(0, Math.min((vw - w) / 2 - 24, ROOM_X_CAP))
  const roomY = Math.max(0, Math.min((vh - h) / 2 - 24, ROOM_Y_CAP))
  const cols = Math.max(1, Math.floor((roomX * 2) / STEP) + 1)
  const rows = Math.max(1, Math.floor((roomY * 2) / STEP) + 1)
  const col = index % cols
  const row = Math.floor(index / cols) % rows
  return {
    dx: Math.round((col - (cols - 1) / 2) * STEP),
    dy: Math.round((row - (rows - 1) / 2) * STEP),
    slots: cols * rows,
  }
}
