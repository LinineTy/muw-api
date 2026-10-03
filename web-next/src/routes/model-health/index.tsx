// @muw-owned

import { createFileRoute, redirect } from '@tanstack/react-router'

import { PublicLayout } from '@/components/layout'
import { ModelHealth } from '@/features/model-health'
import { resolveAuthentication } from '@/lib/auth-session'
import { useAuthStore } from '@/stores/auth-store'

/**
 * 模型健康：登录才可看的独立页，形态与模型广场一致 —— 顶层公开布局加登录守卫，
 * 不挂控制台壳（它不需要多开对照，也不是需要边看边操作的控制台页面）。
 */
export const Route = createFileRoute('/model-health/')({
  beforeLoad: async ({ location }) => {
    // 公开页进来的会话可能还没解析，先按服务端确认再决定是否放行
    await resolveAuthentication()
    const { auth } = useAuthStore.getState()
    if (!auth.user) {
      throw redirect({
        to: '/sign-in',
        search: { redirect: location.href },
      })
    }
  },
  component: ModelHealthPage,
})

function ModelHealthPage() {
  return (
    <PublicLayout showMainContainer={false}>
      <div className='mx-auto w-full max-w-[1280px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
        <ModelHealth />
      </div>
    </PublicLayout>
  )
}
