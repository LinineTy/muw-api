// @muw-owned

import { createFileRoute, redirect } from '@tanstack/react-router'

/**
 * `/next/app` 本身不是功能（没有这个 id）—— 直接访问时回桌面态。
 * 这条路径只是内部路由表的前缀，浏览器地址栏里只该出现 `/next` 与 `/next?app=`。
 */
export const Route = createFileRoute('/_authenticated/next/app/')({
  beforeLoad: () => {
    throw redirect({ to: '/next', replace: true })
  },
})
