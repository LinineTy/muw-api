// @muw-owned
import { createFileRoute, redirect } from '@tanstack/react-router'

import { OAuthConsentPage } from '@/features/oauth-provider/consent-page'
import { useAuthStore } from '@/stores/auth-store'

// 对外提供 OIDC 身份验证时的授权确认页：后端 /oauth/authorize 校验完参数后把浏览器
// 送到这里（请求参数由服务端签名，页面只负责把它交回决策接口）。
// 放在控制台外壳之外（与模型广场同款做法）——授权页是给第三方应用用的独立确认界面，
// 不该带侧边栏；未登录由 beforeLoad 跳登录页，并带回完整地址（含签名参数）以便回跳。
export const Route = createFileRoute('/oauth/consent')({
  validateSearch: (search: Record<string, unknown>) => ({
    request: typeof search.request === 'string' ? search.request : '',
  }),
  beforeLoad: ({ location }) => {
    const { auth } = useAuthStore.getState()
    if (!auth.user) {
      throw redirect({
        to: '/sign-in',
        search: { redirect: location.href },
      })
    }
  },
  component: ConsentRoute,
})

function ConsentRoute() {
  const { request } = Route.useSearch()
  return <OAuthConsentPage request={request} />
}
