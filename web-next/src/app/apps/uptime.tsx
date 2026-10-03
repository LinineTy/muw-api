// @muw-owned

import { UptimePanel } from '@/features/dashboard/components/overview/uptime-panel'

/** 服务可用性：原概览页的独有内容块，概览删除后独立成应用 */
export function Uptime() {
  return (
    <div className='mx-auto w-full max-w-3xl p-4'>
      <UptimePanel />
    </div>
  )
}
