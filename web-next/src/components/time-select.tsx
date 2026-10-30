// @muw-owned
// 一天内的时刻选择：用项目自己的 Select 列出 HH:mm 选项，
// 不依赖 <input type="time">（那会拉起系统时钟控件，和主题风格不搭）。
import { useMemo } from 'react'

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'

type TimeSelectProps = {
  /** 当前值，格式 HH:mm；空串 / undefined 表示未选 */
  value?: string
  onChange: (value: string) => void
  /** 选项间隔（分钟），默认 15 */
  stepMinutes?: number
  id?: string
  ariaLabel?: string
  ariaDescribedBy?: string
  disabled?: boolean
  placeholder?: string
  className?: string
}

const pad = (value: number) => String(value).padStart(2, '0')

/** 生成从 00:00 到 23:xx 的刻度；当前值不在刻度上时补一条，免得选不回来。 */
function buildOptions(value: string | undefined, stepMinutes: number) {
  const step = Math.max(1, Math.min(60, Math.floor(stepMinutes)))
  const options: string[] = []
  for (let minutes = 0; minutes < 24 * 60; minutes += step) {
    options.push(`${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`)
  }
  if (value && !options.includes(value)) {
    options.push(value)
    options.sort()
  }
  return options
}

export function TimeSelect({
  value,
  onChange,
  stepMinutes = 15,
  id,
  ariaLabel,
  ariaDescribedBy,
  disabled,
  placeholder = '--:--',
  className,
}: TimeSelectProps) {
  const options = useMemo(
    () => buildOptions(value, stepMinutes),
    [value, stepMinutes]
  )

  return (
    <Select
      value={value || null}
      onValueChange={(next) => {
        if (next === null) return
        onChange(String(next))
      }}
    >
      <SelectTrigger
        id={id}
        aria-label={ariaLabel}
        aria-describedby={ariaDescribedBy}
        disabled={disabled}
        className={cn('w-28', className)}
      >
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} className='max-h-64'>
        {options.map((option) => (
          <SelectItem key={option} value={option}>
            {option}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
