// @muw-owned
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { getOAuthStats, type OAuthStats } from './api'
import { AccessLogsTable } from './components/access-logs-table'
import { ApplyApplicationDialog } from './components/apply-application-dialog'
import { AuthorizationsTable } from './components/authorizations-table'
import { MyApplicationsTable } from './components/my-applications-table'
import { ReviewQueueTable } from './components/review-queue-table'
import { OAuthStatsCards } from './components/stats-cards'
import { UsagePanel } from './components/usage-panel'
import { OAUTH_QUERY_KEY } from './constants'

const EMPTY_STATS: OAuthStats = {
  applications: 0,
  authorizations: 0,
  token_issued: 0,
  last_issued_at: 0,
  active_users: 0,
  calls: 0,
  failed_calls: 0,
  last_call_at: 0,
}

// 第三方应用控制台：左侧统计（管理员可切全站/仅自己），右侧页签 =
// 我的应用 / 授权记录 / 用量（所有人，聚合口径）/ 调用明细 · 审核队列（仅管理员）。
export function OAuthApplicationsPage() {
  const { t } = useTranslation()
  const role = useAuthStore((state) => state.auth.user?.role ?? 0)
  const isAdmin = role >= ROLE.ADMIN
  const [scope, setScope] = useState<'self' | 'all'>('self')
  const [tab, setTab] = useState('applications')
  const [applyOpen, setApplyOpen] = useState(false)

  const statsQuery = useQuery({
    queryKey: [...OAUTH_QUERY_KEY, 'stats', scope],
    queryFn: () => getOAuthStats(scope),
  })

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('Developer applications')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          {isAdmin ? (
            <Tabs
              value={scope}
              onValueChange={(value) => setScope(value as 'self' | 'all')}
            >
              <TabsList>
                <TabsTrigger value='all'>{t('All')}</TabsTrigger>
                <TabsTrigger value='self'>{t('Only Mine')}</TabsTrigger>
              </TabsList>
            </Tabs>
          ) : null}
          <Button onClick={() => setApplyOpen(true)}>
            {t('Apply for a new application')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='grid h-full min-h-0 grid-rows-[auto_minmax(0,1fr)] gap-4 @md/content:gap-5 @xl/content:grid-cols-[minmax(200px,260px)_minmax(0,1fr)] @xl/content:grid-rows-[minmax(0,1fr)]'>
            <aside
              aria-label={t('Statistics')}
              className='min-h-0 min-w-0 overflow-y-auto'
            >
              <OAuthStatsCards
                stats={statsQuery.data ?? EMPTY_STATS}
                className='grid-cols-2 gap-3 @md/content:grid-cols-4 @xl/content:grid-cols-1'
              />
            </aside>
            <Tabs
              value={tab}
              onValueChange={setTab}
              className='flex min-h-0 min-w-0 flex-col gap-3'
            >
              {/* 窄容器不换行：换行会压住下面那行筛选器/操作，改成横向滚动 */}
              <TabsList className='no-scrollbar w-full justify-start overflow-x-auto'>
                <TabsTrigger value='applications' className='shrink-0'>
                  {t('My applications')}
                </TabsTrigger>
                <TabsTrigger value='authorizations' className='shrink-0'>
                  {t('Authorization records')}
                </TabsTrigger>
                <TabsTrigger value='usage' className='shrink-0'>
                  {t('Usage')}
                </TabsTrigger>
                {isAdmin ? (
                  <TabsTrigger value='calls' className='shrink-0'>
                    {t('Call records')}
                  </TabsTrigger>
                ) : null}
                {isAdmin ? (
                  <TabsTrigger value='review' className='shrink-0'>
                    {t('Application review')}
                  </TabsTrigger>
                ) : null}
              </TabsList>
              <TabsContent value='applications' className='min-h-0 flex-1'>
                <MyApplicationsTable />
              </TabsContent>
              <TabsContent value='authorizations' className='min-h-0 flex-1'>
                <AuthorizationsTable />
              </TabsContent>
              <TabsContent value='usage' className='min-h-0 flex-1'>
                <UsagePanel scope={scope} />
              </TabsContent>
              {isAdmin ? (
                <TabsContent value='calls' className='min-h-0 flex-1'>
                  <AccessLogsTable />
                </TabsContent>
              ) : null}
              {isAdmin ? (
                <TabsContent value='review' className='min-h-0 flex-1'>
                  <ReviewQueueTable />
                </TabsContent>
              ) : null}
            </Tabs>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <ApplyApplicationDialog open={applyOpen} onOpenChange={setApplyOpen} />
    </>
  )
}
