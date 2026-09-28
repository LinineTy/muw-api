// @muw-owned

import { ApiInfoPanel } from '@/features/dashboard/components/overview/api-info-panel'

/** API 信息：原概览页的独有内容块，概览删除后独立成应用 */
export function ApiInfo() {
  return (
    <div className='mx-auto w-full max-w-3xl p-4'>
      <ApiInfoPanel />
    </div>
  )
}
