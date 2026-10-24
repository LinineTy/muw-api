// @muw-owned
import { cn } from '@/lib/utils'

/** 24 桶序列：null = 该时段没有探测（不是 0 分）。 */
export type HealthSeriesPoint = number | null

const VIEW_W = 100
const VIEW_H = 24
const PAD_Y = 2

/**
 * monotone 三次插值（与模型健康页 Recharts `type='monotone'` 同一算法）：
 * 相邻段斜率反号处切线取 0，曲线不会过冲把 99% 画成 100% 以上。
 */
function monotonePath(points: { x: number; y: number }[]): string {
  const n = points.length
  const dx: number[] = []
  const slope: number[] = []
  const tangent: number[] = []
  for (let i = 0; i < n - 1; i++) {
    dx[i] = points[i + 1].x - points[i].x
    slope[i] = dx[i] === 0 ? 0 : (points[i + 1].y - points[i].y) / dx[i]
  }
  tangent[0] = slope[0] ?? 0
  tangent[n - 1] = slope[n - 2] ?? 0
  for (let i = 1; i < n - 1; i++) {
    tangent[i] =
      slope[i - 1] * slope[i] <= 0 ? 0 : (slope[i - 1] + slope[i]) / 2
  }
  for (let i = 0; i < n - 1; i++) {
    if (slope[i] === 0) {
      tangent[i] = 0
      tangent[i + 1] = 0
      continue
    }
    const a = tangent[i] / slope[i]
    const b = tangent[i + 1] / slope[i]
    const h = a * a + b * b
    if (h > 9) {
      const k = 3 / Math.sqrt(h)
      tangent[i] = k * a * slope[i]
      tangent[i + 1] = k * b * slope[i]
    }
  }
  let d = `M${points[0].x.toFixed(2)},${points[0].y.toFixed(2)}`
  for (let i = 0; i < n - 1; i++) {
    const h = dx[i] / 3
    d +=
      `C${(points[i].x + h).toFixed(2)},${(points[i].y + tangent[i] * h).toFixed(2)} ` +
      `${(points[i + 1].x - h).toFixed(2)},${(points[i + 1].y - tangent[i + 1] * h).toFixed(2)} ` +
      `${points[i + 1].x.toFixed(2)},${points[i + 1].y.toFixed(2)}`
  }
  return d
}

/**
 * 模型卡上的 24h 成功率折线：口径与健康页一致——桶内技术成功率、空桶断开、
 * 没有样本时画虚线而不是补 0/100。纵向自适应（卡片只有 30px 高，用 0–100 会压成直线）。
 */
export function ModelCardSparkline(props: {
  series?: HealthSeriesPoint[] | null
  className?: string
}) {
  const series = props.series ?? []
  const values = series.filter((value): value is number => value != null)

  if (values.length === 0) {
    return (
      <svg
        viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
        preserveAspectRatio='none'
        className={cn('block h-full w-full', props.className)}
        aria-hidden='true'
      >
        <line
          x1={0}
          y1={VIEW_H / 2}
          x2={VIEW_W}
          y2={VIEW_H / 2}
          stroke='currentColor'
          strokeWidth={1.2}
          strokeDasharray='3 3'
          vectorEffect='non-scaling-stroke'
          opacity={0.45}
        />
      </svg>
    )
  }

  const min = Math.min(...values)
  const max = Math.max(...values)
  const padding = Math.max(0.4, (max - min) * 0.35)
  const low = min - padding
  const high = max + padding
  const span = high - low || 1
  const toY = (value: number) =>
    VIEW_H - PAD_Y - ((value - low) / span) * (VIEW_H - PAD_Y * 2)

  const segments: { x: number; y: number }[][] = []
  let current: { x: number; y: number }[] = []
  for (let i = 0; i < series.length; i++) {
    const value = series[i]
    if (value == null) {
      if (current.length > 0) segments.push(current)
      current = []
      continue
    }
    current.push({
      x: (i / Math.max(1, series.length - 1)) * VIEW_W,
      y: toY(value),
    })
  }
  if (current.length > 0) segments.push(current)

  return (
    <svg
      viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
      preserveAspectRatio='none'
      className={cn('block h-full w-full overflow-visible', props.className)}
      aria-hidden='true'
    >
      {segments.map((segment) =>
        segment.length === 1 ? (
          <circle
            key={segment[0].x}
            cx={segment[0].x.toFixed(2)}
            cy={segment[0].y.toFixed(2)}
            r={0.9}
            fill='currentColor'
          />
        ) : (
          <path
            key={segment[0].x}
            d={monotonePath(segment)}
            fill='none'
            stroke='currentColor'
            strokeWidth={1.2}
            strokeLinecap='round'
            strokeLinejoin='round'
            vectorEffect='non-scaling-stroke'
          />
        )
      )}
    </svg>
  )
}
