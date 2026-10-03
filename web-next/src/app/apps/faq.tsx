// @muw-owned

import { FAQPanel } from '@/features/dashboard/components/overview/faq-panel'

/** 常见问题：原概览页的独有内容块，概览删除后独立成应用 */
export function Faq() {
  return (
    <div className='mx-auto w-full max-w-3xl p-4'>
      <FAQPanel />
    </div>
  )
}
