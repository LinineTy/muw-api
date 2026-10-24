// @muw-owned
// 模型健康条带的排版算术：画几格、每格多宽。
//
// 视觉尺寸：3px 色块 + 1px 空隙（细版）。命中区（外层 span）按"色块 + 空隙"的标称
// 宽度切分容器 —— 空隙不响应悬停，鼠标必须精确落在色块上才弹层；把空隙算进热区后
// 整条连续可悬停，视觉完全不变（色块仍居中）。
//
// ⚠️ 命中区宽度**按容器实际宽度均分**（containerWidth / count），不用固定 4px：
// 桶数少于容器放得下的格数时（弹窗里的宽条子最常见：636px 放得下 159 格，实际只有
// 145 个桶），固定 4px 只占 580px ⇒ 条子右侧空出一截，最新那格不在最右。均分后
// 整条正好铺满容器，最新一格贴右边缘。
export const BLOCK_SIZE = 3 // px
export const BLOCK_GAP = 1 // px
export const HIT_SIZE = BLOCK_SIZE + BLOCK_GAP // px（标称，只用于算放得下几格）

// layoutStrip 决定这一屏画几格、每格多宽：格数取"容器放得下几格"与"总桶数"的
// 较小者（从最新往回取），每格宽度 = 容器宽度均分给这些格。
export function layoutStrip(
  containerWidth: number,
  bucketCount: number
): { count: number; blockWidth: number } {
  if (bucketCount <= 0) return { count: 0, blockWidth: HIT_SIZE }
  const fit = Math.max(1, Math.floor(containerWidth / HIT_SIZE))
  const count = Math.min(fit, bucketCount)
  // 宽度还没测出来（首帧 / 隐藏）时退回标称 4px，等 ResizeObserver 报上来再均分
  return {
    count,
    blockWidth: containerWidth > 0 ? containerWidth / count : HIT_SIZE,
  }
}
