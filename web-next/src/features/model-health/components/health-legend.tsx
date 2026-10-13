// @muw-owned
import { useTranslation } from 'react-i18next'

// HealthLegend 说明心跳条的读法：每格是一段时间内的探测汇总，颜色按该格成功率
// 从红（全失败）经黄到绿（全成功）连续插值；灰格 = 这段时间没有探测。
export function HealthLegend() {
  const { t } = useTranslation()
  return (
    <div className='text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 px-1 text-xs'>
      <span className='flex items-center gap-1.5'>
        <span
          className='h-2.5 w-6 shrink-0 rounded-[1px]'
          style={{
            background:
              'linear-gradient(to right, var(--destructive), var(--warning), var(--success))',
          }}
        />
        {t('Success rate')}
      </span>
      <span className='flex items-center gap-1.5'>
        <span className='bg-muted-foreground/25 h-2.5 w-[3px] shrink-0 rounded-[1px]' />
        {t('No data')}
      </span>
    </div>
  )
}
