// @muw-owned
import { useTranslation } from 'react-i18next'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ApiInfoPanel } from '@/features/dashboard/components/overview/api-info-panel'
import { FAQPanel } from '@/features/dashboard/components/overview/faq-panel'
import { UptimePanel } from '@/features/dashboard/components/overview/uptime-panel'

/**
 * 服务信息：API 信息 / 常见问答 / 服务状态 三块原本各自成一个应用（更早是概览页拆出来的
 * 独立内容块），合成一个应用、用页签切换。页签只是组件自己的状态，不进地址 —— 与外壳
 * 「功能是应用、应用内部状态不进 URL」的约定一致。
 */
export function ServiceInfo() {
  const { t } = useTranslation()

  return (
    <div className='mx-auto w-full max-w-3xl p-4'>
      <Tabs defaultValue='api-info' className='flex flex-col gap-4'>
        <TabsList className='max-w-full flex-wrap justify-start group-data-horizontal/tabs:h-auto'>
          <TabsTrigger value='api-info'>{t('API Information')}</TabsTrigger>
          <TabsTrigger value='faq'>{t('FAQ')}</TabsTrigger>
          <TabsTrigger value='uptime'>{t('Service Status')}</TabsTrigger>
        </TabsList>
        <TabsContent value='api-info'>
          <ApiInfoPanel />
        </TabsContent>
        <TabsContent value='faq'>
          <FAQPanel />
        </TabsContent>
        <TabsContent value='uptime'>
          <UptimePanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
