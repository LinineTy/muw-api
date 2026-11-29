// @muw-owned

import { createFileRoute, redirect } from '@tanstack/react-router'

import { PublicLayout } from '@/components/layout'
import { ModelHealth } from '@/features/model-health'
import { getModuleAccessForGuard } from '@/lib/nav-modules'
import { useAuthStore } from '@/stores/auth-store'

/**
 * 模型健康：形态与模型广场一致 —— 顶层公开布局 + 模块访问守卫。
 * 是否展示 / 是否要求登录由「设置 → 顶部导航」的 modelHealth 配置决定
 * （默认启用且要求登录，与改造前的硬编码行为一致）。
 */
export const Route = createFileRoute('/model-health/')({
  beforeLoad: async ({ context, location }) => {
    const access = await getModuleAccessForGuard(
      context.queryClient,
      'modelHealth'
    )
    if (!access.enabled) {
      throw redirect({ to: '/' })
    }
    if (access.requireAuth) {
      const { auth } = useAuthStore.getState()
      if (!auth.user) {
        throw redirect({
          to: '/sign-in',
          search: { redirect: location.href },
        })
      }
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
