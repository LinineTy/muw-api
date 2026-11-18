// @muw-owned

import { SidebarProvider } from '@/components/ui/sidebar'
import { LayoutProvider } from '@/context/layout-provider'
import { SearchProvider } from '@/context/search-provider'
import { useIsMobile } from '@/hooks/use-mobile'

import { ApiAddressNoticeDialog } from './api-address-notice'
import { DesktopShell } from './desktop-shell'
import { MobileShell } from './mobile-shell'

/**
 * 外壳选择：窄屏走单窗口形态，其余走多窗口。
 *
 * 两者用的是同一份实例列表与同一套地址语义（`?app=`），差别只在
 * 「同时可见几个」—— 桌面 / 平板多窗口，手机单窗口 + 最近任务。
 *
 * 外壳自带 `LayoutProvider` / `SidebarProvider`：状态栏里的品牌、主题抽屉等
 * 是既有组件，它们要这两个上下文（主层的公开页另有一份）。
 */
export function AppShell() {
  const isMobile = useIsMobile()

  return (
    <LayoutProvider>
      <SearchProvider>
        <SidebarProvider
          defaultOpen={false}
          className='h-svh overflow-hidden'
          data-shell='app'
        >
          {isMobile ? <MobileShell /> : <DesktopShell />}
          {/* 分域后地址不在用户脑子里：进壳先交代一次，勾了不再显示才罢休。 */}
          <ApiAddressNoticeDialog />
        </SidebarProvider>
      </SearchProvider>
    </LayoutProvider>
  )
}
